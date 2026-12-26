package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
	"github.com/shopspring/decimal"
)

const waiverFields = `id,user_id,actor_id,reason,amount_usd,reservation_ids::text[],created_at,coalesce(risk_reference,'')`

func waiverDest(w *service.HoldWaiverReceipt) []any {
	return []any{&w.ID, &w.UserID, &w.ActorID, &w.Reason, &w.AmountUSD, pq.Array(&w.ReservationIDs), &w.CreatedAt, &w.RiskReference}
}

func (r *userRepository) ListHoldWaivers(ctx context.Context, uid int64, offset int) ([]service.HoldWaiverReceipt, error) {
	rows, err := r.sql.QueryContext(ctx, `SELECT `+waiverFields+` FROM billing_hold_waivers WHERE user_id=$1 ORDER BY created_at DESC,id LIMIT 21 OFFSET $2`, uid, offset)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []service.HoldWaiverReceipt{}
	for rows.Next() {
		var w service.HoldWaiverReceipt
		if err := rows.Scan(waiverDest(&w)...); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// Serialize retries of the same operation across replicas, not unrelated
// wallets handled by the same administrator. Wallet and evidence locks still
// protect the actual release. No provider or billing evidence is fabricated.
func (r *userRepository) WaiveBalanceHolds(ctx context.Context, actor, uid int64, req service.HoldWaiverRequest) (*service.HoldWaiverReceipt, error) {
	db, ok := r.sql.(*sql.DB)
	if !ok || actor <= 0 || uid <= 0 || !req.Valid() {
		return nil, errHoldBatch
	}
	digest, err := reviewDigest([]any{actor, uid, req})
	if err != nil {
		return nil, err
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('billing-waiver-operation:'||$1::text,0))`, req.ID); err != nil {
		return nil, err
	}
	var prior service.HoldWaiverReceipt
	var saved string
	err = tx.QueryRowContext(ctx, `SELECT `+waiverFields+`,digest FROM billing_hold_waivers WHERE id=$1`, req.ID).Scan(append(waiverDest(&prior), &saved)...)
	if err == nil {
		if saved != digest || prior.ActorID != actor || prior.UserID != uid {
			return nil, errHoldBatch
		}
		return &prior, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	rows, total, err := lockedWaiverRows(ctx, tx, uid, req)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ReservationID)
	}
	var receipt service.HoldWaiverReceipt
	err = tx.QueryRowContext(ctx, `INSERT INTO billing_hold_waivers
        (id,user_id,actor_id,reason,amount_usd,reservation_ids,digest,risk_reference)
        VALUES ($1,$2,$3,$4,$5,$6::uuid[],$7,nullif($8,''))
        RETURNING `+waiverFields, req.ID, uid, actor, req.Reason, total, pq.Array(ids), digest, req.RiskReference).Scan(waiverDest(&receipt)...)
	if err != nil {
		return nil, err
	}
	// The receipt INSERT can wait for a unique reference or a table lock.
	// Acquire the writer barrier only after that wait, then use a fresh
	// statement. A new intent in the meantime rolls the receipt back too.
	if err = fenceHoldEvidence(ctx, tx, []int64{uid}); err != nil {
		return nil, err
	}
	if err = fenceWaiverKeys(ctx, tx, uid, rows); err != nil {
		return nil, err
	}
	rows, _, err = recheckWaiver(ctx, tx, uid, req)
	if err != nil {
		return nil, err
	}
	if err = releaseCheckedWallet(ctx, tx, uid, rows); err != nil {
		return nil, err
	}
	if err = writeWaiverAudit(ctx, tx, receipt, rows); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return &receipt, nil
}

func lockedWaiverRows(ctx context.Context, tx *sql.Tx, uid int64, req service.HoldWaiverRequest) ([]service.HoldBatchRow, decimal.Decimal, error) {
	selection := make([]service.HoldBatchRow, len(req.Items))

	for i, item := range req.Items {
		selection[i].UserID = uid
		selection[i].ReservationID = item.ReservationID
		selection[i].ErrorID = item.ErrorID
	}
	if err := lockWaiverWallets(ctx, tx, []int64{uid}, selection, req.ExceptionKind != ""); err != nil {
		return nil, decimal.Zero, err
	}
	return recheckWaiver(ctx, tx, uid, req)
}

func recheckWaiver(ctx context.Context, tx *sql.Tx, uid int64, req service.HoldWaiverRequest) ([]service.HoldBatchRow, decimal.Decimal, error) {
	selection := make([]service.HoldBatchRow, len(req.Items))
	expected := make(map[string]service.HoldWaiverItem, len(req.Items))
	for i, item := range req.Items {
		selection[i].UserID = uid
		selection[i].ReservationID = item.ReservationID
		expected[item.ReservationID] = item
	}
	raw, err := json.Marshal(selection)
	if err != nil {
		return nil, decimal.Zero, err
	}
	rows, err := queryHoldBatchRows(ctx, tx, recheckHoldSQL, string(raw), time.Now().UTC().Add(-2*time.Hour))
	if err != nil {
		return nil, decimal.Zero, err
	}
	if len(rows) != len(selection) {
		return nil, decimal.Zero, errHoldBatch
	}
	total := decimal.Zero
	for i, row := range rows {
		item := expected[row.ReservationID]
		// Recompute eligibility under lock. The client cannot choose a disposition
		// or use the evidence endpoint with a waiver-only snapshot.
		snapshot := row.WaiverSnapshot
		if req.ExceptionKind != "" {
			if row.ExceptionKind != req.ExceptionKind || row.Reviewable || row.WaiverSnapshot != "" {
				return nil, decimal.Zero, errHoldBatch
			}
			snapshot = row.ExceptionSnapshot
		} else if row.Reviewable {
			snapshot = row.Snapshot
		}
		if row.UserID != uid || row.ConflictReason != "" || snapshot == "" || snapshot != item.Snapshot || row.ErrorID != item.ErrorID {
			return nil, decimal.Zero, errHoldBatch
		}
		rows[i].Snapshot = snapshot // persisted with each individual audit receipt
		amount, err := decimal.NewFromString(row.AmountUSD)
		if err != nil || !amount.IsPositive() {
			return nil, decimal.Zero, errHoldBatch
		}
		total = total.Add(amount)
	}
	if total.StringFixed(8) != req.ExpectedUSD {
		return nil, decimal.Zero, errHoldBatch
	}
	return rows, total, nil
}

// Persist the exact authenticated billing key in the release transaction.
// Catch even later commands that lost their reservation UUID. No fabricated
// zero-cost claims: collisions fail for review, rather than count as paid.
func fenceWaiverKeys(ctx context.Context, tx *sql.Tx, uid int64, rows []service.HoldBatchRow) error {
	var keyIDs []int64
	var requests, ids []string
	for _, row := range rows {
		if row.APIKeyID == 0 {
			continue
		}
		keyIDs = append(keyIDs, row.APIKeyID)
		requests = append(requests, row.SettlementKey)
		ids = append(ids, row.ReservationID)
	}
	if len(keyIDs) == 0 {
		return nil
	}
	var locked bool
	if err := tx.QueryRowContext(ctx, `SELECT bool_and(pg_try_advisory_xact_lock(hashtextextended('hold-claim:'||id::text,0)))
      FROM (SELECT DISTINCT id FROM unnest($1::bigint[]) k(id)) keys`, pq.Array(keyIDs)).Scan(&locked); err != nil {
		return err
	}
	if !locked {
		return errHoldBatch
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO billing_hold_settlement_fences(user_id,api_key_id,request_id,reservation_id)
        SELECT $1,api,req,rid FROM unnest($2::bigint[],$3::text[],$4::uuid[]) AS k(api,req,rid) WHERE req<>''`, uid, pq.Array(keyIDs), pq.Array(requests), pq.Array(ids))
	return err
}

func writeWaiverAudit(ctx context.Context, tx *sql.Tx, receipt service.HoldWaiverReceipt, rows []service.HoldBatchRow) error {
	raw, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	// Reuse the same late-charge index as verified releases, but with a
	// distinct source. Attempt IDs come only from the locked server snapshot.
	var written int
	err = tx.QueryRowContext(ctx, `WITH input AS MATERIALIZED (
 SELECT * FROM jsonb_to_recordset($1::jsonb) AS r(user_id bigint,reservation_id uuid,gateway_request_id text,amount_usd numeric,
 reserved_total numeric,error_id bigint,api_key_id bigint,snapshot text,attempts jsonb,exception_kind text,diagnosis jsonb,created_at timestamptz)),
 saved AS (INSERT INTO billing_balance_review_audit(waiver_id,user_id,reservation_id,gateway_request_id,amount_usd,reserved_before,
 error_id,api_key_id,evidence_kind,evidence_ref,reviewer,evidence_snapshot,exception_kind,exception_detail)
 SELECT $2,user_id,reservation_id,gateway_request_id,amount_usd,reserved_total,nullif(error_id,0),nullif(api_key_id,0),'platform_waiver',
 'waiver:'||reservation_id::text,'admin:'||$3::text,snapshot,exception_kind,
 CASE WHEN exception_kind IS NOT NULL THEN jsonb_build_object('diagnosis',diagnosis,'held_at',created_at,'attempts',attempts) END
 FROM input RETURNING reservation_id),
 linked AS MATERIALIZED (SELECT modurelay_link_hold_release(r.user_id,r.reservation_id,r.gateway_request_id,
 r.amount_usd,$4,'platform_waiver',r.attempts,r.error_id,r.api_key_id,NULL) FROM input r JOIN saved USING(reservation_id))
 SELECT count(*) FROM linked`, string(raw), receipt.ID, receipt.ActorID, receipt.CreatedAt).Scan(&written)
	if err != nil {
		return err
	}
	if written != len(rows) {
		return errHoldBatch
	}
	return nil
}
