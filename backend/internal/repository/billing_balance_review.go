package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
)

type BalanceHoldReview = service.BalanceHoldReview

// The full wallet is aggregated before filtering for age or a specific ID.
// Client-selected gateway IDs are not unique, nor are they the billing keys.
// Even a zero-cost or archived match stops this non-charge-only repair.
// Wallet activity blocks proof-based review. A waiver may target an older,
// failed request independently, but never take ownership from recovery.
const holdReviewBarrier = `(w.latest >= $2 OR EXISTS(SELECT 1 FROM billing_usage_settlement_jobs j WHERE j.user_id=w.user_id)) AS blocked,
    (EXISTS(SELECT 1 FROM billing_balance_release_proofs p WHERE p.user_id=w.user_id AND p.reservation_id=picked_hold.reservation_id)
    OR EXISTS(SELECT 1 FROM billing_balance_review_audit a WHERE a.user_id=w.user_id AND a.reservation_id=picked_hold.reservation_id)) AS managed`

// Count duplicates for requested keys only. All other holds in each wallet
// are aggregated into one extra bucket, so the window sorts page-sized
// aggregates rather than all rows of a hot wallet. Do not filter by age here.
const holdReviewWalletsSQL = `), picked AS MATERIALIZED (
 SELECT h.* FROM billing_balance_reservations h JOIN requested r USING(user_id,reservation_id)
), buckets AS (
 SELECT h.user_id,k.gateway_request_id,count(*) AS same_id,sum(h.amount_usd) AS subtotal,max(h.created_at) AS newest
 FROM billing_balance_reservations h
 LEFT JOIN (SELECT DISTINCT user_id,gateway_request_id FROM picked) k USING(user_id,gateway_request_id)
 WHERE h.user_id IN (SELECT user_id FROM picked)
 GROUP BY h.user_id,k.gateway_request_id
), stats AS MATERIALIZED (
 SELECT user_id,gateway_request_id,same_id,sum(subtotal) OVER (PARTITION BY user_id) AS detail_total,
        max(newest) OVER (PARTITION BY user_id) AS latest FROM buckets
), selected AS MATERIALIZED (
 SELECT w.*,picked_hold.reservation_id,picked_hold.amount_usd,picked_hold.created_at,picked_hold.deferred_api_key_id,picked_hold.deferred_request_id,
        ` + holdOriginFields + holdReviewBarrier + `
 FROM picked picked_hold JOIN stats w USING(user_id,gateway_request_id)
)`

const inspectBalanceHoldsSQL = `WITH requested AS MATERIALIZED (
 SELECT user_id,reservation_id FROM billing_balance_reservations
 WHERE user_id=$1 AND ($4::boolean OR created_at<$2) AND ($3::uuid IS NULL OR reservation_id=$3)
 ORDER BY amount_usd DESC,reservation_id LIMIT $6 OFFSET $5
` + holdReviewWalletsSQL + holdReviewProjectionSQL + ` ORDER BY h.amount_usd DESC,h.reservation_id`

const reviewConflictJoin = `LEFT JOIN billing_balance_release_proofs conflict ON conflict.user_id=h.user_id AND conflict.reservation_id=h.reservation_id AND conflict.conflict_at IS NOT NULL`

// Pre-upgrade inspection retains the old conservative, diagnostic-only query.
const legacyHoldVeto = `EXISTS (SELECT 1 FROM usage_logs l WHERE l.api_key_id=e.api_key_id AND l.request_id=ANY(keys.ids))
    OR EXISTS (SELECT 1 FROM usage_logs l WHERE l.api_key_id=e.api_key_id AND l.upstream_request_id=ANY(a.ids))
    OR EXISTS (SELECT 1 FROM usage_billing_dedup d WHERE d.api_key_id=e.api_key_id AND d.request_id=ANY(keys.ids))
    OR EXISTS (SELECT 1 FROM usage_billing_dedup_archive d WHERE d.api_key_id=e.api_key_id AND d.request_id=ANY(keys.ids))
    OR EXISTS (SELECT 1 FROM ops_billing_intents i WHERE i.api_key_id=e.api_key_id AND i.request_id=ANY(keys.ids))`
const holdBillingVeto = `bills.facts IS NOT NULL OR h.review_event IS NOT NULL`

const holdReviewProjectionSQL = `
SELECT h.reservation_id,h.gateway_request_id,h.amount_usd,h.created_at,
       t.reserved_usd,u.balance,u.balance-t.reserved_usd,
       coalesce(e.id,0),coalesce(e.api_key_id,0),coalesce(e.request_path,''),coalesce(e.status_code,0),
       coalesce(a.attempts,'[]'::jsonb),
 CASE
  WHEN conflict.conflict_reason IS NOT NULL THEN 'recovery_conflict'
  WHEN t.reserved_usd<>h.detail_total OR t.reserved_usd='NaN'::numeric OR u.balance='NaN'::numeric THEN 'inconsistent_total'
  WHEN u.ops_ledger_coverage_gap IS DISTINCT FROM FALSE OR u.ops_balance_expected IS DISTINCT FROM u.balance THEN 'ledger_review'
  WHEN h.deferred_request_id IS NOT NULL OR h.deferred_api_key_id IS NOT NULL THEN 'deferred'
  WHEN j.review_reason IS NOT NULL THEN 'quarantined'
  WHEN j.id IS NOT NULL THEN 'settlement_job'
  WHEN h.created_at>=$2 THEN 'recent'
  WHEN h.same_id<>1 OR h.gateway_request_id='' OR coalesce(e.matches,0)<>1 OR coalesce(e.api_key_id,0)<=0
    OR e.created_at IS NULL OR e.created_at<h.created_at OR e.created_at>=$2 THEN 'ambiguous_request'
  WHEN ` + holdBillingVeto + `
    THEN 'billing_evidence'
  WHEN a.provider_check IN ('provider_billed','provider_partial','provider_conflict') THEN a.provider_check
  WHEN EXISTS (SELECT 1 FROM billing_usage_settlement_jobs other_job
    WHERE other_job.user_id=h.user_id AND other_job.api_key_id=e.api_key_id AND other_job.request_id=ANY(keys.ids)) THEN 'settlement_job'
  WHEN coalesce(e.request_path,'') NOT IN ('/v1/messages','/v1/responses','/v1/chat/completions') THEN 'unsupported'
  WHEN e.upstream_errors IS NOT NULL AND jsonb_typeof(e.upstream_errors)<>'array' THEN 'incomplete_history'
  WHEN e.error_phase='request' AND e.status_code=400 AND e.upstream_status_code IS NULL AND a.attempts IS NULL
    THEN 'local_review'
  WHEN e.error_phase='upstream' AND e.status_code IN (499,502,503) AND e.upstream_status_code IN (502,503,524,529)
    AND a.complete AND e.upstream_errors->-1->>'upstream_status_code'=e.upstream_status_code::text THEN 'upstream_review'
  ELSE 'incomplete_history'
 END, h.user_id, coalesce(e.client_request_id,''),e.created_at,h.blocked,h.managed,coalesce(a.provider_check,''),coalesce(conflict.conflict_reason,''),
 coalesce(e.status_code BETWEEN 400 AND 599 AND coalesce(e.request_path,'')<>''
   AND (coalesce(e.upstream_status_code,0)=0 OR e.upstream_status_code BETWEEN 400 AND 599)
   AND (e.upstream_errors IS NULL OR jsonb_typeof(e.upstream_errors)='array')
   AND NOT coalesce(a.non_failure,false),false),coalesce(e.upstream_status_code,0),coalesce(e.error_phase,''),
 ` + holdFactsSQL + `
FROM selected h
JOIN users u ON u.id=h.user_id AND u.deleted_at IS NULL
JOIN billing_balance_reservation_totals t ON t.user_id=h.user_id
` + reviewConflictJoin + `
LEFT JOIN billing_usage_settlement_jobs j ON j.reservation_id=h.reservation_id
LEFT JOIN LATERAL (
 SELECT o.id,o.api_key_id,o.client_request_id,o.request_path,o.status_code,o.created_at,
        o.error_phase,o.upstream_status_code,o.upstream_errors,count(*) OVER () AS matches FROM ops_error_logs o
 WHERE o.request_id=h.gateway_request_id AND o.user_id=h.user_id ORDER BY o.id DESC LIMIT 1
) e ON true
LEFT JOIN LATERAL (
 SELECT jsonb_agg(jsonb_build_object('account_id',v->>'account_id','request_id',v->>'upstream_request_id',
                                    'status',v->>'upstream_status_code') ||
                 CASE WHEN f.evidence_ref IS NULL THEN '{}'::jsonb ELSE jsonb_build_object(
                    'provider_status',f.verdict,'provider_ref',f.evidence_ref) END ORDER BY ord) AS attempts,
        CASE WHEN bool_or(f.verdict='conflict') THEN 'provider_conflict'
             WHEN bool_or(f.verdict='billed') THEN 'provider_billed'
             WHEN count(f.evidence_ref)=0 THEN NULL
             WHEN count(f.evidence_ref)<>count(*) OR bool_or(coalesce(v->>'dropped_earlier_attempts','0')<>'0') THEN 'provider_partial'
             WHEN count(DISTINCT f.evidence_ref)<>count(*) OR bool_or(f.verdict<>'unbilled') THEN 'provider_conflict'
             ELSE 'provider_unbilled' END AS provider_check,
        array_agg(v->>'upstream_request_id') AS ids,
        bool_or(jsonb_typeof(v)<>'object' OR coalesce(v->>'upstream_status_code','0') !~ '^(0|[45][0-9]{2})$') AS non_failure,
        bool_and(coalesce(v->>'dropped_earlier_attempts','0')='0'
          AND coalesce(v->>'account_id','') ~ '^[1-9][0-9]*$'
          AND coalesce(trim(v->>'upstream_request_id'),'')<>''
          AND coalesce(v->>'upstream_status_code','') IN ('502','503','524','529')) AS complete
 FROM jsonb_array_elements(` + holdAttemptListSQL + `)
      WITH ORDINALITY AS ev(v,ord)
 LEFT JOIN LATERAL (
     SELECT min(f.evidence_ref) AS evidence_ref,
            CASE WHEN count(*)>1 THEN 'conflict' ELSE min(f.verdict) END AS verdict
     FROM billing_hold_provider_evidence f
     WHERE f.account_id=v->>'account_id' AND f.upstream_request_id=v->>'upstream_request_id'
 ) f ON true
) a ON true
` + holdIdentitySQL + holdEvidenceSQL

const opsAttemptListSQL = `CASE WHEN jsonb_typeof(e.upstream_errors)='array' THEN e.upstream_errors ELSE '[]'::jsonb END`

// Preserve the direct upstream identifier of a zero claim for statement vetoes
// and late-charge tracking even if the asynchronous Ops row was never written.
const holdAttemptListSQL = `coalesce((SELECT x.attempts FROM billing_hold_retained_evidence x
 WHERE x.user_id=h.user_id AND x.reservation_id=h.reservation_id AND x.source='ops_error_logs'),'[]'::jsonb) || (CASE WHEN e.id IS NULL THEN coalesce(h.hold_origin#>'{terminal,attempts}','[]'::jsonb) ELSE ` + opsAttemptListSQL + ` END) || CASE WHEN nullif(h.review_event->>'upstream_id','') IS NOT NULL AND NOT EXISTS (
 SELECT 1 FROM jsonb_array_elements(` + opsAttemptListSQL + `) z WHERE z->>'account_id'=h.review_event->>'account' AND z->>'upstream_request_id'=h.review_event->>'upstream_id')
 THEN jsonb_build_array(jsonb_build_object('account_id',h.review_event->>'account','upstream_request_id',h.review_event->>'upstream_id')) ELSE '[]'::jsonb END`

const legacyHoldKeys = `CROSS JOIN LATERAL (SELECT ARRAY['client:'||NULLIF(trim(e.client_request_id),''),'local:'||h.gateway_request_id,h.gateway_request_id] || a.ids AS ids) keys`

// Client request IDs participate in the fingerprint but are not exposed in the report.
type holdReviewRecord struct {
	service.HoldBatchRow
	clientID string
	loggedAt *time.Time
}

func readHoldReview(rows *sql.Rows) (holdReviewRecord, error) {
	var r holdReviewRecord
	var attempts, facts []byte
	var blocked, managed, failed bool
	var upstreamStatus int
	var phase string
	err := rows.Scan(&r.ReservationID, &r.GatewayRequestID, &r.AmountUSD, &r.CreatedAt,
		&r.ReservedTotal, &r.Balance, &r.Available, &r.ErrorID, &r.APIKeyID, &r.Path,
		&r.Status, &attempts, &r.Disposition, &r.UserID, &r.clientID, &r.loggedAt, &blocked, &managed, &r.ProviderCheck, &r.ConflictReason, &failed, &upstreamStatus, &phase, &facts)
	r.Attempts = json.RawMessage(attempts)
	if err != nil {
		return r, err
	}
	if r.CreatedAt != nil {
		*r.CreatedAt = r.CreatedAt.UTC()
	}
	if r.loggedAt != nil {
		*r.loggedAt = r.loggedAt.UTC()
	}
	if err = r.diagnose(facts, blocked, managed, failed, upstreamStatus, phase); err != nil {
		return r, err
	}
	switch r.Disposition {
	case "upstream_review", "local_review", "incomplete_history", "unsupported":
		// Only a unique, aged request that passed every ledger, billing and
		// settlement veto above can reach this point. Never promote a waiver
		// into proof of non-consumption or issue a proof-review snapshot for it.
		if managed {
			r.Disposition = "recovery_managed"
			break
		}
		if r.ExceptionSnapshot != "" {
			break
		}
		if r.Disposition == "upstream_review" || r.Disposition == "local_review" {
			if !blocked {
				r.Reviewable = true
				r.Snapshot, err = reviewDigest([]any{r.HoldBatchRow, r.clientID, r.loggedAt, string(facts)})
				break
			}
			r.Disposition = "wallet_busy"
		}
		if failed {
			r.WaiverSnapshot, err = reviewDigest([]any{"platform_waiver", r.HoldBatchRow, r.clientID, r.loggedAt, upstreamStatus, phase, string(facts)})
		}
	}
	return r, err
}

func inspectBalanceHolds(ctx context.Context, q sqlQueryer, userID int64, before time.Time, id *uuid.UUID) ([]BalanceHoldReview, error) {
	return inspectBalancePage(ctx, q, userID, before, id, false, 0, 1001)
}

func inspectBalancePage(ctx context.Context, q sqlQueryer, userID int64, before time.Time, id *uuid.UUID, all bool, offset, limit int) ([]BalanceHoldReview, error) {
	return queryBalancePage(ctx, q, inspectBalanceHoldsSQL, userID, before, id, all, offset, limit)
}

func queryBalancePage(ctx context.Context, q sqlQueryer, query string, userID int64, before time.Time, id *uuid.UUID, all bool, offset, limit int) ([]BalanceHoldReview, error) {
	rows, err := q.QueryContext(ctx, query, userID, before, id, all, offset, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []BalanceHoldReview{}
	for rows.Next() {
		r, err := readHoldReview(rows)
		if err != nil {
			return nil, err
		}
		r.ReviewSnapshot = r.Snapshot
		out = append(out, r.BalanceHoldReview)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) > 1000 {
		return nil, errors.New("over 1000 holds; narrow the cutoff for review")
	}
	return out, nil
}

// InspectBalanceHolds runs one read-only snapshot, without migrations or cleanup.
func InspectBalanceHolds(ctx context.Context, db *sql.DB, userID int64, before time.Time) ([]BalanceHoldReview, error) {
	if userID <= 0 || before.IsZero() || before.After(time.Now()) {
		return nil, errors.New("a user and past cutoff are required")
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	// Pre-upgrade CLI reports remain diagnostic only. Never issue a writable
	// snapshot without the recovery, audit and provider evidence tables.
	var current bool
	if err = tx.QueryRowContext(ctx, `SELECT to_regclass('billing_hold_provider_evidence') IS NOT NULL AND to_regprocedure('modurelay_hold_client_reused(bigint,text,uuid,text)') IS NOT NULL AND to_regclass('billing_hold_retained_evidence') IS NOT NULL AND to_regprocedure('modurelay_retain_usage_evidence(regclass)') IS NOT NULL AND to_regclass('billing_hold_retired_usage_keys') IS NOT NULL AND EXISTS (SELECT 1 FROM pg_attribute WHERE attrelid=to_regclass('billing_hold_waivers') AND attname='risk_reference' AND NOT attisdropped)`).Scan(&current); err != nil {
		return nil, err
	}
	if !current {
		query := strings.Replace(inspectBalanceHoldsSQL, holdReviewBarrier, "true AS blocked, true AS managed", 1)
		query = strings.Replace(query, holdBillingVeto, legacyHoldVeto, 1)
		query = strings.Replace(query, holdOriginFields, "", 1)
		query = strings.Replace(query, holdAttemptListSQL, opsAttemptListSQL, 1)
		query = strings.Replace(query, holdFactsSQL, "'{}'::jsonb", 1)
		query = strings.Replace(query, holdIdentitySQL+holdEvidenceSQL, legacyHoldKeys, 1)
		query = strings.Replace(query, reviewConflictJoin, "LEFT JOIN (SELECT NULL::text conflict_reason) conflict ON true", 1)
		query = strings.Replace(query, "billing_hold_provider_evidence f", "(SELECT NULL::text account_id,NULL::text upstream_request_id,NULL::text evidence_ref,NULL::text verdict WHERE false) f", 1)
		rows, err := queryBalancePage(ctx, tx, query, userID, before, nil, false, 0, 1001)
		for i := range rows {
			if rows[i].Disposition == "recovery_managed" {
				rows[i].Disposition = "upgrade_required"
			}
		}
		return rows, err
	}
	return inspectBalanceHolds(ctx, tx, userID, before, nil)
}

// BalanceHoldProof references independent operator-verified evidence covering
// EVERY attempt. A report, a status code or the absence of a bill is not proof.
type BalanceHoldProof struct {
	UserID, ErrorID                     int64
	Before                              time.Time
	ReservationID                       uuid.UUID
	GatewayRequestID, AmountUSD         string
	Kind, Reference, Reviewer, Snapshot string
}

var reviewIdentifier = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.:-]{2,127}$`)

// ReleaseReviewedBalanceHold requires verified non-consumption and a drained
// wallet (CLI or step-up admin approval). Do not automatically retry an unknown COMMIT outcome.
func ReleaseReviewedBalanceHold(ctx context.Context, db *sql.DB, p BalanceHoldProof) error {
	required := ""
	switch p.Kind {
	case "confirmed_not_sent":
		required = "local_review"
	case "provider_confirmed_unbilled":
		required = "upstream_review"
	default:
		return errors.New("missing verified non-consumption evidence kind")
	}
	if len(p.Snapshot) != 64 || p.UserID <= 0 || p.ErrorID <= 0 || p.ReservationID == uuid.Nil || p.Before.IsZero() || p.Before.After(time.Now().Add(-2*time.Hour)) ||
		!reviewIdentifier.MatchString(p.Reference) || !reviewIdentifier.MatchString(p.Reviewer) {
		return errors.New("invalid review identity or cutoff")
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	id := p.ReservationID
	if err = lockBatchWallets(ctx, tx, []int64{p.UserID}, []service.HoldBatchRow{{UserID: p.UserID, BalanceHoldReview: BalanceHoldReview{ReservationID: id.String(), ErrorID: p.ErrorID}}}); err != nil {
		return fmt.Errorf("wallet is busy or hold changed: %w", err)
	}
	report, err := inspectBalanceHolds(ctx, tx, p.UserID, p.Before, &id)
	if err != nil {
		return err
	}
	if len(report) != 1 {
		return errors.New("hold missing or outside reviewed scope")
	}
	r := report[0]
	if !r.Reviewable || r.ReviewSnapshot != p.Snapshot || r.Disposition != required || r.GatewayRequestID != p.GatewayRequestID || r.AmountUSD != p.AmountUSD || r.ErrorID != p.ErrorID {
		return errors.New("unsafe release: evidence, identity, amount or disposition mismatch")
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO billing_balance_review_audit
        (user_id,reservation_id,gateway_request_id,amount_usd,reserved_before,error_id,api_key_id,evidence_kind,evidence_ref,reviewer,evidence_snapshot)
        VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, p.UserID, id, r.GatewayRequestID, r.AmountUSD, r.ReservedTotal, r.ErrorID, r.APIKeyID, p.Kind, p.Reference, p.Reviewer, p.Snapshot)
	if err != nil {
		return err
	}
	if count, err := result.RowsAffected(); err != nil || count != 1 {
		return errors.New("missing audit receipt")
	}
	if err = releaseCheckedWallet(ctx, tx, p.UserID, []service.HoldBatchRow{{UserID: p.UserID, BalanceHoldReview: r}}); err != nil {
		return err
	}
	return tx.Commit()
}

// The list is live, unlike the sampled top-five patrol shortcuts. Count and
// paginate wallets, not individual holds. Amounts in the aged view exclude
// recent holds, but available balance always accounts for the whole wallet.
func (r *userRepository) BalanceHoldAlerts(ctx context.Context, q service.HoldAlertQuery) ([]service.HoldAlert, error) {
	if q.Offset < 0 || q.UserID < 0 {
		return nil, errHoldBatch
	}
	const inventory = `WITH holds AS (
    SELECT user_id, count(*) AS n, sum(amount_usd) AS amount, min(created_at) AS oldest,
           count(*) FILTER (WHERE created_at < now()-interval '2 hours') AS aged
    FROM billing_balance_reservations
    WHERE ($2::bigint=0 OR user_id=$2) AND ($3::boolean OR created_at < now()-interval '2 hours')
    GROUP BY user_id
 )
 SELECT t.user_id,coalesce(h.n,0),CASE WHEN $3 THEN t.reserved_usd ELSE h.amount END AS amount,
        h.oldest,u.balance-t.reserved_usd,coalesce(h.aged,0),
        $3 AND t.reserved_usd<>coalesce(h.amount,0),count(*) OVER ()
 FROM billing_balance_reservation_totals t
 JOIN users u ON u.id=t.user_id AND u.deleted_at IS NULL
 LEFT JOIN holds h ON h.user_id=t.user_id
 WHERE ($2=0 OR t.user_id=$2) AND (h.n>0 OR ($3 AND t.reserved_usd>0))
 ORDER BY (coalesce(h.aged,0)>0) DESC,amount DESC,t.user_id LIMIT 21 OFFSET $1`
	rows, err := r.sql.QueryContext(ctx, inventory, q.Offset, q.UserID, q.IncludeRecent)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []service.HoldAlert{}
	for rows.Next() {
		var a service.HoldAlert
		if err = rows.Scan(&a.UserID, &a.Count, &a.Amount, &a.Oldest, &a.Available, &a.AgedCount, &a.Inconsistent, &a.TotalUsers); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *userRepository) BalanceHoldDetails(ctx context.Context, uid int64, offset int) (*service.BalanceHoldPage, error) {
	items, err := inspectBalancePage(ctx, r.sql, uid, time.Now().Add(-2*time.Hour), nil, true, offset, 21)
	if err != nil {
		return nil, err
	}
	more := len(items) > 20
	if more {
		items = items[:20]
	}
	return &service.BalanceHoldPage{Mode: "postgres", Items: items, More: more}, nil
}

func (r *userRepository) ApproveBalanceHold(ctx context.Context, uid int64, id uuid.UUID, actor int64, input service.BalanceHoldApproval) error {
	db, ok := r.sql.(*sql.DB)
	if !ok || !input.ConfirmDrained || actor <= 0 || uid <= 0 {
		return errors.New("approval unavailable")
	}
	return ReleaseReviewedBalanceHold(ctx, db, BalanceHoldProof{
		UserID: uid, ReservationID: id, Snapshot: input.Snapshot, ErrorID: input.ErrorID, Before: time.Now().Add(-2 * time.Hour),
		GatewayRequestID: input.GatewayRequestID, AmountUSD: input.AmountUSD, Kind: input.Kind,
		Reference: input.Reference, Reviewer: fmt.Sprintf("admin:%d", actor),
	})
}
