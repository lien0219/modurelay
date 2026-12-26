package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/shopspring/decimal"
)

var _ service.AdminHoldBatches = (*userRepository)(nil)
var errHoldBatch = errors.New("invalid, unsafe or changed hold batch")

// Restrict expensive diagnostics to the selected page, but compute totals,
// duplicate gateway IDs and drain barriers against each WHOLE wallet.
const batchProjectionSQL = holdReviewWalletsSQL + holdReviewProjectionSQL + ` ORDER BY h.user_id,h.reservation_id`

const scanHoldStart = `WITH requested AS MATERIALIZED (
 SELECT h.user_id,h.reservation_id FROM billing_balance_reservations h
 JOIN users u ON h.user_id=u.id AND u.deleted_at IS NULL
 WHERE (h.user_id,h.reservation_id)>($1::bigint,$3::uuid) AND h.created_at<$2`
const scanHoldEnd = ` ORDER BY h.user_id,h.reservation_id LIMIT 101` + batchProjectionSQL
const scanHoldSQL = scanHoldStart + scanHoldEnd
const scanWalletSQL = scanHoldStart + ` AND h.user_id=$4` + scanHoldEnd

const recheckHoldSQL = `WITH requested AS MATERIALIZED (
 SELECT * FROM jsonb_to_recordset($1::jsonb) AS r(user_id bigint,reservation_id uuid)` + batchProjectionSQL

func reviewDigest(value any) (string, error) {
	b, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(b)), nil
}

func queryHoldBatchRows(ctx context.Context, q sqlQueryer, query string, args ...any) ([]service.HoldBatchRow, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []service.HoldBatchRow{}
	for rows.Next() {
		r, err := readHoldReview(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r.HoldBatchRow)
	}
	return out, rows.Err()
}

func (r *userRepository) ScanHoldBatch(ctx context.Context, actor int64, c service.HoldCursor) (*service.HoldScan, error) {
	cutoff := time.Now().UTC().Add(-2 * time.Hour)
	if actor <= 0 || c.AfterUserID < 0 || c.Before.After(cutoff) || (c.AfterUserID == 0) != (c.AfterReservationID == uuid.Nil) || (c.AfterUserID > 0 && c.Before.IsZero()) {
		return nil, errHoldBatch
	}
	if c.Before.IsZero() {
		c.Before = cutoff.Truncate(time.Microsecond)
	}
	query := scanHoldSQL
	args := []any{c.AfterUserID, c.Before, c.AfterReservationID}
	if c.WalletID != 0 {
		if c.WalletID < 0 || (c.AfterUserID != 0 && c.AfterUserID != c.WalletID) {
			return nil, errHoldBatch
		}
		query = scanWalletSQL
		args = append(args, c.WalletID)
	}
	rows, err := queryHoldBatchRows(ctx, r.sql, query, args...)
	if err != nil {
		return nil, err
	}
	page := &service.HoldScan{ID: uuid.New(), Items: rows}
	if len(rows) > 100 {
		page.Items = rows[:100]
		last := rows[99]
		id, err := uuid.Parse(last.ReservationID)
		if err != nil {
			return nil, err
		}
		page.Next = &service.HoldCursor{WalletID: c.WalletID, Before: c.Before, AfterUserID: last.UserID, AfterReservationID: id}
	}
	return page, nil
}

// Immutable batch content, including every attempt and the independent evidence
// reference. The client never supplies an amount, disposition or reviewer ID.
func batchDigest(b *service.HoldBatch) (string, error) {
	return reviewDigest([]any{b.ID, b.PreparedBy, b.Count, b.Users, b.AmountUSD, b.Items})
}

func checkSelection(actor int64, req service.HoldBatchRequest) ([]int64, error) {
	if actor <= 0 || !req.Verified || req.ID == uuid.Nil || len(req.Items) < 1 || len(req.Items) > 100 {
		return nil, errHoldBatch
	}
	users := map[int64]bool{}
	refs, ids := map[string]bool{}, map[string]bool{}
	for _, v := range req.Items {
		id, err := uuid.Parse(v.ReservationID)
		if err != nil || id == uuid.Nil || id.String() != v.ReservationID || ids[v.ReservationID] || v.UserID <= 0 || len(v.Snapshot) != 64 || !reviewIdentifier.MatchString(v.Reference) || refs[v.Reference] {
			return nil, errHoldBatch
		}
		users[v.UserID], ids[v.ReservationID], refs[v.Reference] = true, true, true
	}
	if len(users) > 20 {
		return nil, errHoldBatch
	}
	keys := make([]int64, 0, len(users))
	for id := range users {
		keys = append(keys, id)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	return keys, nil
}

func rebuildBatch(ctx context.Context, tx *sql.Tx, actor int64, req service.HoldBatchRequest, users int) (*service.HoldBatch, error) {
	raw, err := json.Marshal(req.Items)
	if err != nil {
		return nil, err
	}
	rows, err := queryHoldBatchRows(ctx, tx, recheckHoldSQL, string(raw), time.Now().UTC().Add(-2*time.Hour))
	if err != nil {
		return nil, err
	}
	if len(rows) != len(req.Items) {
		return nil, errHoldBatch
	}
	byID := make(map[string]service.HoldBatchSelection, len(rows))
	refs := make([]string, 0, len(rows))
	for _, v := range req.Items {
		byID[v.ReservationID] = v
		refs = append(refs, v.Reference)
	}
	total := decimal.Zero
	for i, row := range rows {
		selected := byID[row.ReservationID]
		if !row.Reviewable || row.UserID != selected.UserID || row.Snapshot != selected.Snapshot {
			return nil, errHoldBatch
		}
		amount, err := decimal.NewFromString(row.AmountUSD)
		if err != nil || !amount.IsPositive() {
			return nil, errHoldBatch
		}
		total = total.Add(amount)
		rows[i].Reference = selected.Reference
	}
	var used bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM billing_balance_review_audit WHERE evidence_ref=ANY($1::text[]))`, pq.Array(refs)).Scan(&used); err != nil {
		return nil, err
	}
	if used {
		return nil, errHoldBatch
	}
	b := &service.HoldBatch{ID: req.ID, PreparedBy: actor, Count: len(rows), Users: users, AmountUSD: total.StringFixed(8), Items: rows}
	b.Digest, err = batchDigest(b)
	return b, err
}

const holdBatchColumns = `id,digest,prepared_by,created_at,expires_at,applied_at IS NULL AND expires_at<=clock_timestamp(),
    coalesce(applied_by,0),applied_at,item_count,user_count,amount_usd`

func batchFields(b *service.HoldBatch) []any {
	return []any{&b.ID, &b.Digest, &b.PreparedBy, &b.CreatedAt, &b.ExpiresAt, &b.Expired, &b.AppliedBy, &b.AppliedAt, &b.Count, &b.Users, &b.AmountUSD}
}

func readBatch(ctx context.Context, q sqlQueryer, actor int64, id uuid.UUID, lock bool) (*service.HoldBatch, error) {
	query := `SELECT ` + holdBatchColumns + `,items FROM billing_balance_review_batches WHERE id=$1`
	if lock {
		query += ` FOR UPDATE`
	}
	var b service.HoldBatch
	var raw []byte
	if err := scanSingleRow(ctx, q, query, []any{id}, append(batchFields(&b), &raw)...); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &b.Items); err != nil {
		return nil, err
	}
	digest, err := batchDigest(&b)
	if err != nil || digest != b.Digest {
		return nil, errHoldBatch
	}
	b.CanApply = actor > 0 && b.AppliedAt == nil && !b.Expired
	return &b, nil
}

func (r *userRepository) GetHoldBatch(ctx context.Context, actor int64, id uuid.UUID) (*service.HoldBatch, error) {
	return readBatch(ctx, r.sql, actor, id, false)
}

func (r *userRepository) ListHoldBatches(ctx context.Context, offset int) ([]service.HoldBatch, error) {
	rows, err := r.sql.QueryContext(ctx, `SELECT `+holdBatchColumns+` FROM billing_balance_review_batches ORDER BY created_at DESC,id LIMIT 21 OFFSET $1`, offset)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []service.HoldBatch{}
	for rows.Next() {
		var b service.HoldBatch
		if err := rows.Scan(batchFields(&b)...); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (r *userRepository) PrepareHoldBatch(ctx context.Context, actor int64, req service.HoldBatchRequest) (*service.HoldBatch, error) {
	keys, err := checkSelection(actor, req)
	if err != nil {
		return nil, err
	}
	db, ok := r.sql.(*sql.DB)
	if !ok {
		return nil, errHoldBatch
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	b, err := rebuildBatch(ctx, tx, actor, req, len(keys))
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(b.Items)
	if err != nil {
		return nil, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO billing_balance_review_batches (id,prepared_by,item_count,user_count,amount_usd,items,digest)
      VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT (id) DO NOTHING`, b.ID, actor, b.Count, b.Users, b.AmountUSD, string(raw), b.Digest)
	if err != nil {
		return nil, err
	}
	stored, err := readBatch(ctx, tx, actor, b.ID, false)
	if err != nil {
		return nil, err
	}
	if stored.Digest != b.Digest || stored.Expired {
		return nil, errHoldBatch
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return stored, nil
}

// Lock wallets in a global order. Re-read under READ COMMITTED only AFTER all
// locks are held, so a gateway that just committed cannot be missed.
func lockBatchWallets(ctx context.Context, tx *sql.Tx, keys []int64, items []service.HoldBatchRow) error {
	if err := lockWaiverWallets(ctx, tx, keys, items, false); err != nil {
		return err
	}
	return fenceHoldEvidence(ctx, tx, keys)
}

// Shared writer locks are taken by the primary, including on other replicas.
// Do not wait on a writer that might already need the wallet lock. The caller
// must perform a fresh READ COMMITTED review after this statement returns.
func fenceHoldEvidence(ctx context.Context, tx *sql.Tx, keys []int64) error {
	var locked bool
	err := tx.QueryRowContext(ctx, `SELECT bool_and(pg_try_advisory_xact_lock(hashtextextended('hold-evidence:'||uid::text,0)))
        FROM unnest($1::bigint[]) AS wallets(uid)`, pq.Array(keys)).Scan(&locked)
	if err != nil {
		return err
	}
	if !locked {
		return errHoldBatch
	}
	return nil
}

func lockWaiverWallets(ctx context.Context, tx *sql.Tx, keys []int64, items []service.HoldBatchRow, allowMissing bool) error {
	// Do not let a new statement arrive between the last evidence check
	// and manual release. Compatible with other readers and other reviews.
	if _, err := tx.ExecContext(ctx, `LOCK TABLE billing_hold_provider_evidence IN SHARE MODE NOWAIT`); err != nil {
		return err
	}
	for _, uid := range keys {
		var locked bool
		if err := tx.QueryRowContext(ctx, `SELECT pg_try_advisory_xact_lock(`+billingBalanceHoldLock+`)`, uid).Scan(&locked); err != nil {
			return err
		}
		if !locked {
			return errHoldBatch
		}
	}
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM (SELECT id FROM users WHERE id=ANY($1::bigint[]) ORDER BY id FOR UPDATE NOWAIT) u`, pq.Array(keys)).Scan(&n); err != nil {
		return err
	}
	if n != len(keys) {
		return errHoldBatch
	}
	raw, err := json.Marshal(items)
	if err != nil {
		return err
	}
	if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM (
      SELECT h.reservation_id FROM billing_balance_reservations h
      JOIN jsonb_to_recordset($1::jsonb) AS r(user_id bigint,reservation_id uuid) USING(user_id,reservation_id)
      ORDER BY h.user_id,h.reservation_id FOR UPDATE OF h NOWAIT) x`, string(raw)).Scan(&n); err != nil {
		return err
	}
	if n != len(items) {
		return errHoldBatch
	}
	// Freeze existing Ops attempts while the next fresh snapshot is validated.
	// Only an explicit exception can have no log; a fresh review must still
	// reproduce this exact absence and the server-side exception snapshot.
	required := len(items)
	if allowMissing {
		for _, row := range items {
			if row.ErrorID == 0 {
				required--
			}
		}
	}
	if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM (
        SELECT e.id FROM ops_error_logs e JOIN jsonb_to_recordset($1::jsonb) AS r(user_id bigint,error_id bigint)
        ON e.user_id=r.user_id AND e.id=r.error_id ORDER BY e.id FOR SHARE OF e NOWAIT) matched`, string(raw)).Scan(&n); err != nil {
		return err
	}
	if n != required {
		return errHoldBatch
	}
	return nil
}

func releaseReviewedBatch(ctx context.Context, tx *sql.Tx, b *service.HoldBatch, keys []int64, actor int64) error {
	// Never skip a duplicate evidence reference: even one conflict rolls back
	// every wallet. reserved_before is the pre-batch total for that wallet.
	result, err := tx.ExecContext(ctx, `INSERT INTO billing_balance_review_audit
      (batch_id,user_id,reservation_id,gateway_request_id,amount_usd,reserved_before,error_id,api_key_id,evidence_kind,evidence_ref,reviewer,evidence_snapshot)
      SELECT b.id,r.user_id,r.reservation_id,r.gateway_request_id,r.amount_usd,r.reserved_total,r.error_id,r.api_key_id,
      CASE r.disposition WHEN 'local_review' THEN 'confirmed_not_sent' WHEN 'upstream_review' THEN 'provider_confirmed_unbilled' END,
      r.reference,$2,r.snapshot FROM billing_balance_review_batches b CROSS JOIN LATERAL jsonb_to_recordset(b.items) AS r(
        user_id bigint,reservation_id uuid,gateway_request_id text,amount_usd numeric,reserved_total numeric,error_id bigint,
        api_key_id bigint,disposition text,reference text,snapshot text) WHERE b.id=$1`, b.ID, fmt.Sprintf("admin:%d", actor))
	if err != nil {
		return err
	}
	written, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if written != int64(b.Count) {
		return errHoldBatch
	}
	for _, uid := range keys {
		if err := releaseCheckedWallet(ctx, tx, uid, b.Items); err != nil {
			return err
		}
	}
	return nil
}

func releaseCheckedWallet(ctx context.Context, tx *sql.Tx, uid int64, items []service.HoldBatchRow) error {
	var ids []string
	var before, balance string
	delta := decimal.Zero
	for _, row := range items {
		if row.UserID != uid {
			continue
		}
		ids = append(ids, row.ReservationID)
		before, balance = row.ReservedTotal, row.Balance
		amount, err := decimal.NewFromString(row.AmountUSD)
		if err != nil {
			return err
		}
		delta = delta.Add(amount)
	}
	if err := releaseDurableBalanceInTx(ctx, tx, uid, ids, nil); err != nil {
		return err
	}
	var ok bool
	err := tx.QueryRowContext(ctx, `SELECT t.reserved_usd=$2::numeric-$3::numeric AND u.balance=$4::numeric
          AND NOT EXISTS(SELECT 1 FROM billing_balance_reservations WHERE user_id=$1 AND reservation_id=ANY($5::uuid[]))
          AND t.reserved_usd=coalesce((SELECT sum(amount_usd) FROM billing_balance_reservations WHERE user_id=$1),0)
          FROM billing_balance_reservation_totals t JOIN users u ON u.id=t.user_id WHERE t.user_id=$1`, uid, before, delta, balance, pq.Array(ids)).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return errHoldBatch
	}
	return nil
}

func (r *userRepository) ApplyHoldBatch(ctx context.Context, actor int64, id uuid.UUID, confirm service.HoldBatchConfirmation) (*service.HoldBatch, error) {
	db, ok := r.sql.(*sql.DB)
	if !ok || actor <= 0 || id == uuid.Nil || !confirm.Verified || !confirm.ConfirmDrained || len(confirm.Digest) != 64 {
		return nil, errHoldBatch
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	b, err := readBatch(ctx, tx, actor, id, true)
	if err != nil {
		return nil, err
	}
	if b.Digest != confirm.Digest {
		return nil, errHoldBatch
	}
	if b.AppliedAt != nil && b.AppliedBy == actor {
		return b, nil
	}
	if !b.CanApply {
		return nil, errHoldBatch
	}
	req := service.HoldBatchRequest{ID: b.ID, Verified: true}
	for _, row := range b.Items {
		req.Items = append(req.Items, service.HoldBatchSelection{UserID: row.UserID, ReservationID: row.ReservationID, Snapshot: row.Snapshot, Reference: row.Reference})
	}
	keys, err := checkSelection(b.PreparedBy, req)
	if err != nil {
		return nil, err
	}
	if err = lockBatchWallets(ctx, tx, keys, b.Items); err != nil {
		return nil, err
	}
	current, err := rebuildBatch(ctx, tx, b.PreparedBy, req, len(keys))
	if err != nil {
		return nil, err
	}
	if current.Digest != b.Digest {
		return nil, errHoldBatch
	}
	if err = releaseReviewedBatch(ctx, tx, current, keys, actor); err != nil {
		return nil, err
	}
	err = tx.QueryRowContext(ctx, `UPDATE billing_balance_review_batches SET applied_by=$2,applied_at=clock_timestamp()
      WHERE id=$1 AND applied_at IS NULL AND expires_at>clock_timestamp() RETURNING applied_at`, id, actor).Scan(&b.AppliedAt)
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	b.AppliedBy = actor
	b.CanApply = false
	return b, nil
}
