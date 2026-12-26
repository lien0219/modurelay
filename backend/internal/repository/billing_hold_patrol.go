package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

// No Ops log joins, request payloads, per-user metric labels or financial
// writes. Only one replica runs the aggregate in each sample window. Peers
// reuse the last committed snapshot, even while a refresh is in progress.
// A ratio uses the sum of unresolved (not normal in-flight) USD divided by
// the positive ledger balance. Buckets are disjoint. A 2-minute floor and
// sustained alert rules keep short bursts and deferred jobs out of the ratio.
const patrolHoldSQL = `WITH wallets AS (
 SELECT h.user_id,u.balance,t.reserved_usd,
    count(*) FILTER (WHERE h.created_at<now()-interval '2 hours') AS aged,
    sum(h.amount_usd) FILTER (WHERE h.created_at<now()-interval '2 hours') AS aged_usd,
    min(h.created_at) FILTER (WHERE h.created_at<now()-interval '2 hours') AS oldest,
    count(*) FILTER (WHERE h.created_at<now()-interval '2 hours' AND state.missing) AS missing_proof,
    count(*) FILTER (WHERE h.created_at<now()-interval '2 hours' AND h.review_event IS NOT NULL) AS marked_review,
    count(*) FILTER (WHERE h.created_at<now()-interval '24 hours' AND state.missing) AS unresolved_day,
    sum(h.amount_usd) FILTER (WHERE h.created_at<now()-interval '2 hours' AND state.missing) AS missing_usd,
    bool_or(h.created_at<now()-interval '10 minutes' AND state.missing) AS unresolved,
    sum(h.amount_usd) FILTER (WHERE state.missing OR p.conflict_at IS NOT NULL) AS suspect
 FROM billing_balance_reservations h
 JOIN users u ON u.id=h.user_id AND u.deleted_at IS NULL
 JOIN billing_balance_reservation_totals t ON t.user_id=h.user_id
 LEFT JOIN billing_balance_release_proofs p ON p.user_id=h.user_id AND p.reservation_id=h.reservation_id AND p.completed_at IS NULL
 LEFT JOIN billing_usage_settlement_jobs j ON j.reservation_id=h.reservation_id
 CROSS JOIN LATERAL (SELECT h.deferred_request_id IS NULL AND p.reservation_id IS NULL AND j.reservation_id IS NULL AS missing) state
 WHERE h.created_at<now()-interval '2 minutes'
 GROUP BY h.user_id,u.balance,t.reserved_usd
), aged AS (
 SELECT coalesce(sum(aged),0)::bigint AS aged, coalesce(sum(aged_usd),0)::text AS aged_usd,
    coalesce(floor(extract(epoch FROM now()-min(oldest))),0)::bigint AS oldest_seconds,
    coalesce(sum(marked_review),0)::bigint AS marked_review,coalesce(sum(unresolved_day),0)::bigint AS unresolved_day,
    coalesce(sum(missing_proof),0)::bigint AS missing_proof,coalesce(sum(missing_usd),0)::text AS missing_usd,
    count(*) FILTER (WHERE unresolved AND balance<=reserved_usd) AS blocked_users,
    count(*) FILTER (WHERE balance>0 AND suspect>=balance*0.5 AND suspect<balance*0.8) AS elevated_users,
    count(*) FILTER (WHERE balance>0 AND suspect>=balance*0.8) AS critical_users
 FROM wallets
), outstanding AS MATERIALIZED (
 SELECT p.user_id,p.amount_usd,p.claims,p.conflict_at,p.created_at
 FROM billing_balance_release_proofs p WHERE p.completed_at IS NULL AND (p.conflict_at IS NULL OR EXISTS
   (SELECT 1 FROM billing_balance_reservations h WHERE h.user_id=p.user_id AND h.reservation_id=p.reservation_id))
), backlog AS (
 SELECT count(*) FILTER(WHERE conflict_at IS NULL) AS pending,
    count(*) FILTER(WHERE conflict_at IS NULL AND claims>=3) AS repeated,
    count(*) FILTER(WHERE conflict_at IS NOT NULL) AS conflicts,
    coalesce(sum(amount_usd) FILTER(WHERE conflict_at IS NOT NULL),0)::text AS conflict_usd,
    coalesce(floor(extract(epoch FROM now()-min(created_at) FILTER(WHERE conflict_at IS NULL))),0)::bigint AS oldest_pending
 FROM outstanding
), attention AS (
 SELECT user_id,0 AS priority FROM outstanding WHERE conflict_at IS NOT NULL
 UNION ALL
 SELECT user_id,CASE WHEN suspect>=balance*0.8 THEN 1 ELSE 2 END FROM wallets
 WHERE (balance>0 AND suspect>=balance*0.5) OR (unresolved AND balance<=reserved_usd)
)
UPDATE billing_hold_patrol SET sampled_at=now(),sample=to_jsonb(a)||to_jsonb(b)||
   jsonb_build_object('sampled_at',floor(extract(epoch FROM now()))::bigint,
     'patrol_only',EXISTS(SELECT 1 FROM billing_hold_recovery_pauses WHERE resumed_at IS NULL),
     'retained_usage',(SELECT count(*) FROM billing_balance_reservations h JOIN billing_hold_retained_evidence m
                       USING(user_id,reservation_id) WHERE m.source='usage_logs'),
     'late_charges_24h',(SELECT count(*) FROM billing_hold_late_charges WHERE detected_at>=now()-interval '24 hours'),
     'attention_users',ARRAY(SELECT user_id FROM attention GROUP BY user_id ORDER BY min(priority),user_id LIMIT 5))
 FROM aged a,backlog b WHERE singleton RETURNING sample`

// A bounded primary lookup off the admission path; never scan a wallet or
// release funds in response to repeated denials.
func (r *userRepository) DepletedHoldWallets(ctx context.Context, ids []int64) ([]int64, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	if len(ids) > 128 {
		return nil, errors.New("hold pressure sample too large")
	}
	rows, err := r.sql.QueryContext(ctx, `SELECT u.id FROM users u JOIN billing_balance_reservation_totals t ON u.id=t.user_id
        WHERE u.id=ANY($1::bigint[]) AND u.deleted_at IS NULL AND u.balance>0 AND t.reserved_usd>=u.balance`, pq.Array(ids))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var result []int64
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		result = append(result, id)
	}
	return result, rows.Err()
}

func (r *userRepository) SampleHoldPatrol(ctx context.Context) (service.HoldPatrol, bool, error) {
	var result service.HoldPatrol
	db, ok := r.sql.(*sql.DB)
	if !ok || db == nil {
		return result, false, errors.New("hold patrol requires primary")
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return result, false, err
	}
	defer func() { _ = tx.Rollback() }()
	var fresh bool
	err = tx.QueryRowContext(ctx, `SELECT true FROM billing_hold_patrol WHERE singleton AND
        (sampled_at IS NULL OR sampled_at<=now()-interval '55 seconds') FOR UPDATE SKIP LOCKED`).Scan(&fresh)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return result, false, err
	}
	query := `SELECT sample FROM billing_hold_patrol WHERE singleton`
	if fresh {
		query = patrolHoldSQL
	}
	var raw []byte
	if err = tx.QueryRowContext(ctx, query).Scan(&raw); err != nil {
		return result, false, err
	}
	if len(raw) > 0 {
		if err = json.Unmarshal(raw, &result); err != nil {
			return result, false, err
		}
	}
	return result, fresh, tx.Commit()
}
