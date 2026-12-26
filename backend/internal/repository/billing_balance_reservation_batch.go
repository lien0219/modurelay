package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/shopspring/decimal"
)

var _ service.DurableBalanceBatchStore = (*userRepository)(nil)

// ReserveDurableBalanceBatch makes one authoritative decision for a bounded
// group of requests for the same user. The writer holds the SAME advisory
// lock as ordinary reservations and settlement. Return individual successes
// only after the transaction is acknowledged. No schema or ledger fork.
func (r *userRepository) ReserveDurableBalanceBatch(ctx context.Context, userID int64, minimum decimal.Decimal, items []service.DurableBalanceBatchItem) ([]service.DurableBalanceBatchDecision, error) {
	if userID <= 0 || len(items) == 0 || len(items) > service.DurableAdaptiveBalanceBatchMaxItems || minimum.IsNegative() {
		return nil, errors.New("invalid durable balance batch")
	}
	withPressure := false
	ids, requestIDs, amounts := make([]string, len(items)), make([]string, len(items)), make([]string, len(items))
	ages := make([]int64, len(items))
	origins := make([]string, len(items))
	for i, item := range items {
		id, err := uuid.Parse(item.ReservationID)
		if err != nil || id == uuid.Nil || id.String() != item.ReservationID || !item.Amount.IsPositive() ||
			!item.Amount.Equal(item.Amount.Truncate(service.UsageBillingMonetaryScale)) || item.MaxPendingAgeSeconds < 0 || item.MaxPendingAgeSeconds > 3600 {
			return nil, errors.New("invalid durable balance batch item")
		}
		ids[i], requestIDs[i], amounts[i] = item.ReservationID, item.GatewayRequestID, item.Amount.StringFixed(service.UsageBillingMonetaryScale)
		origins[i] = encodeHoldOrigin(item)
		ages[i] = int64(item.MaxPendingAgeSeconds)
		withPressure = withPressure || item.MaxPendingAgeSeconds > 0
	}
	db, ok := r.sql.(*sql.DB)
	if !ok || db == nil {
		return nil, errors.New("primary database for balance reservations is unavailable")
	}
	started := time.Now()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	service.ObserveDurableBalanceAdmission(service.DurableBalanceBegin, time.Since(started))
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	// Apply the transaction-local lock timeout and sync mode before waiting
	// for the wallet, in one round trip. Only a pre-write lock miss is safe
	// for the caller to retry with the same reservation IDs.
	started = time.Now()
	_, err = tx.ExecContext(ctx, lockDurableBalanceBatchWalletSQL, userID)
	service.ObserveDurableBalanceAdmission(service.DurableBalanceLock, time.Since(started))
	if err != nil {
		var pgErr *pq.Error
		if errors.As(err, &pgErr) && pgErr.Code == "55P03" {
			return nil, service.ErrDurableBalanceWalletLockBusy
		}
		return nil, err
	}
	// Keep the lock statement separate for a fresh READ COMMITTED snapshot.
	// Once held, make the decisions AND writes in one round trip: do not hold
	// the wallet lock while the gateway scans/serializes the accepted items.
	query := reserveDurableBalanceBatchSQL
	if withPressure {
		query = reserveDurableBalanceBatchPressureSQL
	}
	started = time.Now()
	decisions, accepted, err := readDurableBalanceBatchDecisions(ctx, tx, query, len(items), userID, pq.Array(ids), pq.Array(requestIDs), pq.Array(amounts), pq.Array(ages), minimum, pq.Array(origins))
	service.ObserveDurableBalanceAdmission(service.DurableBalanceWrite, time.Since(started))
	if err != nil {
		return nil, holdAdmissionError(err)
	}
	if !accepted {
		return decisions, nil // no writes; deferred rollback releases the lock
	}
	started = time.Now()
	err = tx.Commit()
	service.ObserveDurableBalanceAdmission(service.DurableBalanceCommit, time.Since(started))
	if err != nil {
		return nil, err // do not infer either success or a releasable batch
	}
	return decisions, nil
}

func readDurableBalanceBatchDecisions(ctx context.Context, tx *sql.Tx, query string, count int, args ...any) ([]service.DurableBalanceBatchDecision, bool, error) {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = rows.Close() }()
	decisions := make([]service.DurableBalanceBatchDecision, 0, count)
	var accepted bool
	for rows.Next() {
		var position int
		var granted, busy, persisted, invalidWallet, coveredAlone bool
		if err := rows.Scan(&position, &granted, &busy, &persisted, &invalidWallet, &coveredAlone); err != nil {
			return nil, false, err
		}
		if invalidWallet {
			return nil, false, errInvalidDurableWallet
		}
		if position != len(decisions)+1 || granted != persisted || (granted && busy) {
			return nil, false, errors.New("inconsistent durable balance batch decisions or holds")
		}
		switch {
		case granted:
			accepted = true
			decisions = append(decisions, service.DurableBalanceBatchAdmitted)
		case busy:
			decisions = append(decisions, service.DurableBalanceBatchBusy)
		case coveredAlone:
			decisions = append(decisions, service.DurableBalanceBatchReserved)
		default:
			decisions = append(decisions, service.DurableBalanceBatchInsufficient)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	if err := rows.Close(); err != nil {
		return nil, false, err
	}
	if len(decisions) != count {
		return nil, false, fmt.Errorf("durable balance batch incomplete decisions: %d/%d", len(decisions), count)
	}
	return decisions, accepted, nil
}

// Materialize the GUC changes before executing the lock function. The
// separate next statement must still take a fresh READ COMMITTED snapshot.
const lockDurableBalanceBatchWalletSQL = `WITH settings AS MATERIALIZED (
    SELECT set_config('lock_timeout', '20ms', true), set_config('synchronous_commit', 'on', true)
)
SELECT pg_advisory_xact_lock(` + billingBalanceHoldLock + `) FROM settings`

var reserveDurableBalanceBatchSQL = buildReserveDurableBalanceBatchSQL(`0::double precision`)
var reserveDurableBalanceBatchPressureSQL = buildReserveDurableBalanceBatchSQL(`COALESCE((
    SELECT extract(epoch FROM (now() - created_at))::double precision
    FROM billing_usage_settlement_jobs WHERE user_id=$1 AND review_reason IS NULL
    ORDER BY created_at LIMIT 1), 0)`)

func buildReserveDurableBalanceBatchSQL(pressure string) string {
	// At most 64 rows. The walk exactly preserves queue order: an unfunded
	// item does not consume funds or prevent a smaller subsequent estimate.
	// Numeric arithmetic and the prior primary total remain authoritative.
	return `WITH RECURSIVE input AS MATERIALIZED (
    SELECT id, left(request_id,255) AS request_id, amount, pending_age, position
    FROM unnest($2::uuid[],$3::text[],$4::numeric[],$5::bigint[])
    WITH ORDINALITY AS h(id,request_id,amount,pending_age,position)
), wallet AS MATERIALIZED (
    SELECT COALESCE((SELECT balance FROM users WHERE id=$1 AND deleted_at IS NULL),0) AS balance,
           COALESCE((SELECT reserved_usd FROM billing_balance_reservation_totals WHERE user_id=$1),0) AS reserved,
           ` + pressure + ` AS oldest
), candidates AS MATERIALIZED (
    SELECT i.*, (i.pending_age>0 AND w.oldest>i.pending_age) AS busy
    FROM input i CROSS JOIN wallet w
), budget AS MATERIALIZED (
    SELECT b.*,
        (NOT invalid_wallet AND balance>0 AND balance>=$6::numeric) AS can_spend,
        available>=COALESCE((SELECT sum(amount) FROM candidates WHERE NOT busy),0) AS batch_fits
    FROM (
        SELECT balance, balance-reserved AS available,
               ` + invalidDurableWalletSQL + ` AS invalid_wallet
        FROM wallet
    ) b
), allocation AS (
    -- The common funded cohort uses one aggregate and no recursive work.
    -- Only a wallet near depletion needs ordered, per-request allocation.
    SELECT 0::bigint AS position,available,false AS granted FROM budget WHERE can_spend AND NOT batch_fits
    UNION ALL
    SELECT i.position, a.available - CASE WHEN decision.granted THEN i.amount ELSE 0::numeric END, decision.granted
    FROM allocation a JOIN candidates i ON i.position=a.position+1
    CROSS JOIN LATERAL (SELECT (NOT i.busy AND a.available>=i.amount) AS granted) decision
), decisions AS MATERIALIZED (
    SELECT i.*, b.invalid_wallet, b.can_spend AND b.balance>=i.amount AS covered_alone,
           COALESCE(a.granted,(b.batch_fits AND b.can_spend AND NOT i.busy)) AS granted
    FROM candidates i CROSS JOIN budget b LEFT JOIN allocation a USING (position)
), planned AS MATERIALIZED (
    SELECT id,request_id,amount,position FROM decisions WHERE granted
), held AS (
    INSERT INTO billing_balance_reservation_totals AS totals (user_id,reserved_usd)
    SELECT $1::bigint,sum(amount) FROM planned HAVING count(*)>0
    ON CONFLICT (user_id) DO UPDATE SET reserved_usd=totals.reserved_usd+EXCLUDED.reserved_usd
    RETURNING user_id
), persisted AS (
    INSERT INTO billing_balance_reservations (user_id,reservation_id,gateway_request_id,amount_usd,hold_origin)
    SELECT h.user_id,p.id,p.request_id,p.amount,($7::text[])[p.position]::jsonb FROM held h CROSS JOIN planned p
    RETURNING reservation_id
)
SELECT d.position,d.granted,d.busy,(p.reservation_id IS NOT NULL),d.invalid_wallet,d.covered_alone
FROM decisions d LEFT JOIN persisted p ON p.reservation_id=d.id ORDER BY d.position`
}

// Only for acknowledged reservations that were never handed to a handler.
func (r *userRepository) ReleaseDurableBalanceBatch(ctx context.Context, userID int64, ids []string) error {
	if userID <= 0 || len(ids) == 0 || len(ids) > service.DurableAdaptiveBalanceBatchMaxItems {
		return errors.New("invalid durable balance batch release")
	}
	return r.releaseDurableBalances(ctx, userID, ids)
}
