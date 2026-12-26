package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
	"github.com/shopspring/decimal"
)

var _ service.DurableBalanceReservationStore = (*userRepository)(nil)

func (r *userRepository) WalletBalanceText(ctx context.Context, userID int64) (string, error) {
	var amount string
	err := scanSingleRow(ctx, r.sql, `SELECT balance::text FROM users WHERE id=$1`, []any{userID}, &amount)
	return amount, err
}

// One snapshot on the writer. No additional work on the gateway admission path.
func (r *userRepository) GetBalanceReservationSummary(ctx context.Context, userID int64) (*service.BalanceReservationSummary, error) {
	var v service.BalanceReservationSummary
	err := scanSingleRow(ctx, r.sql, `SELECT u.balance, coalesce(t.reserved_usd,0),u.balance-coalesce(t.reserved_usd,0),
        count(h.reservation_id),count(*) FILTER (WHERE h.created_at < now()-interval '2 hours'),
        coalesce(sum(h.amount_usd) FILTER (WHERE h.created_at>=now()-interval '2 hours'),0::numeric(28,8)),
        coalesce(sum(h.amount_usd) FILTER (WHERE h.created_at<now()-interval '2 hours'),0::numeric(28,8)),
        coalesce(t.reserved_usd,0)<>coalesce(sum(h.amount_usd),0)
        FROM users u LEFT JOIN billing_balance_reservation_totals t ON t.user_id=u.id
        LEFT JOIN billing_balance_reservations h ON h.user_id=u.id
        WHERE u.id=$1 GROUP BY u.balance,t.reserved_usd`, []any{userID}, &v.Balance, &v.Reserved, &v.Available, &v.Count, &v.OlderThan2h, &v.RecentUSD, &v.AgedUSD, &v.Inconsistent)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// Only a balance mutation/hold release in the same transaction may reduce the
// pending total. Read committed and a separate statement AFTER getting this
// lock are necessary: a snapshot taken before the lock could observe the old
// balance without the already-released hold.
const billingBalanceHoldLock = `hashtextextended('billing-balance-reservations:' || $1::text, 0)`

// PostgreSQL numeric orders NaN above ordinary balances. Compare the numeric
// sentinels explicitly: neither a corrupted balance nor reservation total
// authorizes a hold or counts as normal insufficient funds.
const invalidDurableWalletSQL = `(balance IN ('NaN'::numeric,'Infinity'::numeric,'-Infinity'::numeric)
    OR reserved IN ('NaN'::numeric,'Infinity'::numeric,'-Infinity'::numeric))`

var errInvalidDurableWallet = errors.New("invalid durable balance or reservation total")

func (r *userRepository) ReserveDurableBalance(ctx context.Context, userID int64, id, requestID string, amount, minimum decimal.Decimal, resize bool) (bool, error) {
	ok, err := r.ReserveDurableBalanceDetailed(ctx, userID, id, requestID, amount, minimum, resize)
	if err == service.ErrBalanceReserved {
		return false, nil
	}
	return ok, err
}

func (r *userRepository) ReserveDurableBalanceDetailed(ctx context.Context, userID int64, id, requestID string, amount, minimum decimal.Decimal, resize bool) (bool, error) {
	return r.ReserveDurableBalanceItem(ctx, userID, service.DurableBalanceBatchItem{ReservationID: id, GatewayRequestID: requestID, Amount: amount}, minimum, resize)
}

type admissionOrigin struct {
	// New HTTP holds cannot silently become legacy orphans if the observer
	// fails to write a terminal or the process exits during handoff.
	TrackedHTTP bool                    `json:"tracked_http,omitempty"`
	Terminal    *service.HoldHTTPReturn `json:"terminal,omitempty"`
	Key         int64                   `json:"key,omitempty"`
	Client      string                  `json:"client,omitempty"`
	Route       string                  `json:"route,omitempty"`
	Model       string                  `json:"model,omitempty"`
}

func encodeHoldOrigin(i service.DurableBalanceBatchItem) string {
	bounded := func(v string, limit int) string {
		if len(v) > limit || strings.ContainsRune(v, 0) {
			return ""
		}
		return strings.TrimSpace(v)
	}
	data, _ := json.Marshal(admissionOrigin{TrackedHTTP: strings.HasPrefix(i.Route, "/"), Key: i.APIKeyID, Client: bounded(i.ClientID, 255), Route: bounded(i.Route, 256), Model: bounded(i.Model, 200)})
	return string(data)
}

// Compare against the same locked wallet as admission. Keep identity and
// amount in the same INSERT; resizing must preserve the original identity.
func (r *userRepository) ReserveDurableBalanceItem(ctx context.Context, userID int64, item service.DurableBalanceBatchItem, minimum decimal.Decimal, resize bool) (bool, error) {
	id, requestID, amount := item.ReservationID, item.GatewayRequestID, item.Amount
	db, ok := r.sql.(*sql.DB)
	if !ok || db == nil {
		return false, errors.New("primary database for balance reservations is unavailable")
	}
	started := time.Now()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	service.ObserveDurableBalanceAdmission(service.DurableBalanceBegin, time.Since(started))
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	// Require a synchronous commit for protected money even if a database
	// default was tuned for non-financial writes. Standby durability still
	// depends on the server's replication and promotion policy.
	var locked bool
	var commitMode string
	started = time.Now()
	err = tx.QueryRowContext(ctx, `SELECT pg_try_advisory_xact_lock(`+billingBalanceHoldLock+`), set_config('synchronous_commit', 'on', true)`, userID).Scan(&locked, &commitMode)
	service.ObserveDurableBalanceAdmission(service.DurableBalanceLock, time.Since(started))
	if err != nil {
		return false, err
	}
	if !locked {
		return false, service.ErrDurableBalanceWalletLockBusy
	}

	// Maintain an exact O(1) counter, never sum the user's active requests on
	// admission. The resize operation replaces a Gemini estimate in place;
	// a failed resize leaves the old hold intact for the input-only charge.
	var allowed, blocked, invalidWallet, heldOnly bool
	args := []any{userID, id, requestID, amount, minimum, resize, encodeHoldOrigin(item)}
	pressure := `SELECT false AS busy`
	if seconds := service.DurableUsagePendingAgeLimit(ctx); seconds > 0 {
		// Keep the new table out of the non-enrolled path. Only this user's
		// aged ready/retry jobs can block their new reservations.
		pressure = `SELECT EXISTS (SELECT 1 FROM billing_usage_settlement_jobs
			WHERE user_id=$1 AND review_reason IS NULL AND created_at < now()-($8::int * interval '1 second')) AS busy`
		args = append(args, seconds)
	}
	started = time.Now()
	err = tx.QueryRowContext(ctx, `
WITH pressure AS (`+pressure+`), prior AS (
    SELECT amount_usd FROM billing_balance_reservations
    WHERE user_id = $1 AND reservation_id = $2 AND $6::boolean
), wallet AS MATERIALIZED (
    SELECT w.*, `+invalidDurableWalletSQL+` AS invalid_wallet
    FROM (
        SELECT u.id AS user_id, u.balance, COALESCE(t.reserved_usd, 0) AS reserved
        FROM users u LEFT JOIN billing_balance_reservation_totals t ON t.user_id = u.id
        WHERE u.id = $1 AND u.deleted_at IS NULL
    ) w
), candidate AS (
    SELECT w.user_id, COALESCE(prior.amount_usd, 0) AS old_amount
    FROM wallet w LEFT JOIN prior ON true
    WHERE NOT (SELECT busy FROM pressure) AND NOT w.invalid_wallet AND w.balance > 0
      AND w.balance >= $5::numeric
      AND CASE WHEN $6::boolean THEN prior.amount_usd IS NOT NULL AND w.reserved >= prior.amount_usd ELSE true END
      AND w.balance >= w.reserved - COALESCE(prior.amount_usd, 0) + $4::numeric
), created AS (
    INSERT INTO billing_balance_reservations (user_id, reservation_id, gateway_request_id, amount_usd,hold_origin)
    SELECT user_id, $2, left($3, 255), $4, $7::jsonb FROM candidate WHERE NOT $6::boolean
    RETURNING user_id
), resized AS (
    UPDATE billing_balance_reservations b SET amount_usd = $4::numeric FROM candidate c
    WHERE $6::boolean AND b.user_id = c.user_id AND b.reservation_id = $2
    RETURNING b.user_id
), updated AS (
    INSERT INTO billing_balance_reservation_totals AS totals (user_id, reserved_usd)
    SELECT c.user_id, $4::numeric FROM candidate c
    JOIN (SELECT user_id FROM created UNION ALL SELECT user_id FROM resized) changed USING (user_id)
    ON CONFLICT (user_id) DO UPDATE SET reserved_usd = totals.reserved_usd + EXCLUDED.reserved_usd - (SELECT old_amount FROM candidate)
    RETURNING user_id
)
SELECT EXISTS (SELECT 1 FROM updated), (SELECT busy FROM pressure),
       EXISTS (SELECT 1 FROM wallet WHERE invalid_wallet),
       EXISTS (SELECT 1 FROM wallet w LEFT JOIN prior ON true
               WHERE w.balance >= GREATEST($4::numeric,$5::numeric) AND w.balance>0
               AND (NOT $6::boolean OR prior.amount_usd IS NOT NULL)
               AND w.balance-w.reserved+coalesce(prior.amount_usd,0)<$4::numeric)`, args...).Scan(&allowed, &blocked, &invalidWallet, &heldOnly)
	service.ObserveDurableBalanceAdmission(service.DurableBalanceWrite, time.Since(started))
	if err != nil {
		return false, holdAdmissionError(err)
	}
	if invalidWallet {
		return false, errInvalidDurableWallet
	}
	if blocked {
		return false, service.ErrDurableBalanceSettlementBacklog
	}
	if !allowed {
		if heldOnly {
			return false, service.ErrBalanceReserved
		}
		return false, nil
	}
	started = time.Now()
	err = tx.Commit()
	service.ObserveDurableBalanceAdmission(service.DurableBalanceCommit, time.Since(started))
	if err != nil {
		// An unknown commit may leave an orphan hold, but must not let the
		// request reach the provider or retry with a different hold.
		return false, err
	}
	return true, nil
}

func (r *userRepository) ReleaseDurableBalance(ctx context.Context, userID int64, id string) error {
	return r.releaseDurableBalances(ctx, userID, []string{id})
}

func (r *userRepository) releaseDurableBalances(ctx context.Context, userID int64, ids []string) error {
	db, ok := r.sql.(*sql.DB)
	if !ok || db == nil {
		return errors.New("primary database for balance reservations is unavailable")
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := releaseDurableBalanceInTx(ctx, tx, userID, ids, nil); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *userRepository) BindDeferredVideoReservation(ctx context.Context, userID int64, id string, apiKeyID int64, requestID string) error {
	if apiKeyID <= 0 || requestID == "" || len(requestID) > 255 {
		return errors.New("invalid deferred video reservation key")
	}
	// An association cannot be substituted with another task. The update
	// only touches the hold, not its amount or the balance aggregate.
	result, err := r.sql.ExecContext(ctx, `
UPDATE billing_balance_reservations
SET deferred_api_key_id = $3, deferred_request_id = $4
WHERE user_id = $1 AND reservation_id = $2
  AND (deferred_request_id IS NULL OR (deferred_api_key_id = $3 AND deferred_request_id = $4))`, userID, id, apiKeyID, requestID)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errors.New("deferred video reservation was not associated")
	}
	return nil
}

// Requires proven non-dispatch, verified non-billing, an authorized platform
// waiver, or a successful/identical claim in THIS transaction. Never debits.
func releaseDurableBalanceInTx(ctx context.Context, tx *sql.Tx, userID int64, ids []string, jobs []usageBillingRequestKey) error {
	if len(ids) == 0 && len(jobs) == 0 {
		return nil
	}
	var jobIDs []string
	var keyIDs []int64
	if len(jobs) != 0 {
		jobIDs, keyIDs = make([]string, len(jobs)), make([]int64, len(jobs))
		for i, key := range jobs {
			jobIDs[i], keyIDs[i] = key.requestID, key.apiKeyID
		}
	}
	// Migrations 314/323 take the same lock and then use separate statements
	// on the server. Don't wait for another gateway round trip while locked.
	started := time.Now()
	_, err := tx.ExecContext(ctx, `SELECT modurelay_release_balance_holds($1,$2::uuid[],$3::text[],$4::bigint[])`,
		userID, pq.Array(ids), pq.Array(jobIDs), pq.Array(keyIDs))
	service.ObserveDurableBalanceAdmission(service.DurableBalanceRelease, time.Since(started))
	if err != nil {
		observeHoldSettlementFailure(err)
	}
	return err
}
