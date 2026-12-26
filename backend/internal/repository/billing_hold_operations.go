package repository

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/lib/pq"
)

var statementRequestID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.:/-]{0,254}$`)

// ImportHoldStatement accepts explicit provider decisions only. Never infer
// non-consumption from an empty statement, missing row or a zero dollar charge.
// The account is supplied by the operator, not by untrusted CSV columns.
func ImportHoldStatement(ctx context.Context, db *sql.DB, accountID int64, input io.Reader, apply bool) (int64, error) {
	if accountID <= 0 {
		return 0, errors.New("positive upstream account ID required")
	}
	const limit = 4 << 20
	data, err := io.ReadAll(io.LimitReader(input, limit+1))
	if err != nil || len(data) > limit {
		return 0, errors.New("failed reading statement or exceeded 4 MiB")
	}
	reader := csv.NewReader(bytes.NewReader(data))
	reader.FieldsPerRecord = 3
	header, err := reader.Read()
	if err != nil || !slices.Equal(header, []string{"upstream_request_id", "verdict", "evidence_ref"}) {
		return 0, errors.New("expected upstream_request_id,verdict,evidence_ref")
	}
	var ids, verdicts, refs []string
	for {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil || len(ids) >= 10000 || !statementRequestID.MatchString(row[0]) || (row[1] != "billed" && row[1] != "unbilled") || !reviewIdentifier.MatchString(row[2]) {
			return 0, fmt.Errorf("invalid or excess record %d", len(ids)+2)
		}
		ids = append(ids, row[0])
		verdicts = append(verdicts, row[1])
		refs = append(refs, row[2])
	}
	if len(ids) == 0 {
		return 0, errors.New("empty statement")
	}
	if !apply {
		return int64(len(ids)), nil
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(ctx, `SET LOCAL synchronous_commit=on`); err != nil {
		return 0, err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO billing_hold_provider_evidence(account_id,upstream_request_id,verdict,evidence_ref)
        SELECT $1,id,v,ref FROM unnest($2::text[],$3::text[],$4::text[]) AS t(id,v,ref)
        ORDER BY id,ref,v ON CONFLICT DO NOTHING`, strconv.FormatInt(accountID, 10), pq.Array(ids), pq.Array(verdicts), pq.Array(refs))
	if err != nil {
		return 0, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return n, nil
}

type HoldArchiveResult struct {
	ExpiredLookupKeys int `json:"expired_lookup_keys,omitempty"`
	Proofs            int `json:"proofs"`
	Receipts          int `json:"receipts"`
}

// Archive at most 500 of each type per invocation. Keep original manual
// audit identities online forever for evidence uniqueness and replay checks.
// A copy failure rolls back the whole chunk, including the proof move.
func ArchiveHoldHistory(ctx context.Context, db *sql.DB, before time.Time, apply bool) (HoldArchiveResult, error) {
	var counts HoldArchiveResult
	if before.IsZero() || before.After(time.Now().Add(-90*24*time.Hour)) {
		return counts, errors.New("retention must be at least 90 days")
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: !apply})
	if err != nil {
		return counts, err
	}
	defer func() { _ = tx.Rollback() }()
	if apply {
		if _, err = tx.ExecContext(ctx, `SET LOCAL synchronous_commit=on`); err != nil {
			return counts, err
		}
	}
	// 336 stores only reverse lookup keys for late links, not ledger rows.
	// Keep every key while there is a hold predating its retirement. Bound pruning
	// like the other archive operations, including the read-only preview.
	var hasKeys bool
	if err = tx.QueryRowContext(ctx, `SELECT to_regclass('billing_hold_retired_usage_keys') IS NOT NULL`).Scan(&hasKeys); err != nil {
		return counts, err
	}
	if hasKeys {
		const candidates = `SELECT k.user_id,k.upstream,k.request_key FROM billing_hold_retired_usage_keys k
            WHERE k.retired_at<$1 AND NOT EXISTS (SELECT 1 FROM billing_balance_reservations h WHERE h.user_id=k.user_id AND h.created_at<=k.retired_at)
            ORDER BY k.retired_at,k.user_id,k.upstream,k.request_key LIMIT 500`
		query := `SELECT count(*) FROM (` + candidates + `) chosen`
		if apply {
			query = `WITH chosen AS MATERIALIZED (` + candidates + ` FOR UPDATE OF k SKIP LOCKED),
                removed AS (DELETE FROM billing_hold_retired_usage_keys k USING chosen c
                  WHERE (k.user_id,k.upstream,k.request_key)=(c.user_id,c.upstream,c.request_key)
                  AND k.retired_at<$1 RETURNING 1)
                SELECT count(*) FROM removed`
		}
		if err = tx.QueryRowContext(ctx, query, before).Scan(&counts.ExpiredLookupKeys); err != nil {
			return HoldArchiveResult{}, err
		}
	}
	const proofs = `SELECT p.* FROM billing_balance_release_proofs p WHERE p.completed_at IS NOT NULL AND p.completed_at<$1
        AND NOT EXISTS(SELECT 1 FROM billing_balance_reservations h WHERE h.user_id=p.user_id AND h.reservation_id=p.reservation_id)
        AND NOT EXISTS(SELECT 1 FROM billing_usage_settlement_jobs j WHERE j.reservation_id=p.reservation_id)
        ORDER BY p.completed_at,p.user_id,p.reservation_id LIMIT 500`
	const receipts = `SELECT a.* FROM billing_balance_review_audit a WHERE a.created_at<$1
        AND NOT EXISTS(SELECT 1 FROM billing_hold_review_archive c WHERE c.user_id=a.user_id AND c.reservation_id=a.reservation_id)
        ORDER BY a.created_at,a.user_id,a.reservation_id LIMIT 500`
	if !apply {
		err = tx.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM (`+proofs+`) p),(SELECT count(*) FROM (`+receipts+`) a)`, before).Scan(&counts.Proofs, &counts.Receipts)
		return counts, err
	}
	var candidates, moved int
	err = tx.QueryRowContext(ctx, `WITH chosen AS MATERIALIZED (`+proofs+` FOR UPDATE OF p SKIP LOCKED),
        saved AS (INSERT INTO billing_hold_proof_archive
          (user_id,reservation_id,amount_usd,gateway_request_id,held_at,proof_kind,created_at,next_check_at,completed_at,outcome,claims,correlation)
          SELECT user_id,reservation_id,amount_usd,gateway_request_id,held_at,proof_kind,created_at,next_check_at,completed_at,outcome,claims,correlation
          FROM chosen RETURNING user_id,reservation_id),
        moved AS (DELETE FROM billing_balance_release_proofs p USING saved s WHERE p.user_id=s.user_id AND p.reservation_id=s.reservation_id
          AND p.completed_at IS NOT NULL RETURNING p.reservation_id)
        SELECT (SELECT count(*) FROM chosen),(SELECT count(*) FROM saved),(SELECT count(*) FROM moved)`, before).Scan(&candidates, &counts.Proofs, &moved)
	if err != nil {
		return HoldArchiveResult{}, err
	}
	if candidates != moved || moved != counts.Proofs {
		return HoldArchiveResult{}, errors.New("incomplete proof archive")
	}
	err = tx.QueryRowContext(ctx, `WITH chosen AS MATERIALIZED (`+receipts+` FOR UPDATE OF a SKIP LOCKED),
        saved AS (INSERT INTO billing_hold_review_archive(user_id,reservation_id,receipt)
         SELECT user_id,reservation_id,to_jsonb(a) FROM chosen a RETURNING reservation_id)
        SELECT (SELECT count(*) FROM chosen),count(*) FROM saved`, before).Scan(&candidates, &counts.Receipts)
	if err != nil {
		return HoldArchiveResult{}, err
	}
	if candidates != counts.Receipts {
		return HoldArchiveResult{}, errors.New("incomplete manual receipt archive")
	}
	if err = tx.Commit(); err != nil {
		return HoldArchiveResult{}, err
	}
	return counts, nil
}

// ReconcileHoldStatements is the read-only scheduled counterpart of the
// interactive scan. Export no raw logs or writable snapshots. Consumers must
// require a final summary and a successful exit before publishing the report.
func ReconcileHoldStatements(ctx context.Context, db *sql.DB, out io.Writer) error {
	return reconcileHoldReport(ctx, db, out, false)
}

// ReconcileReleasedHolds skips the active wallet scan for large installations.
func ReconcileReleasedHolds(ctx context.Context, db *sql.DB, out io.Writer) error {
	return reconcileHoldReport(ctx, db, out, true)
}

func reconcileHoldReport(ctx context.Context, db *sql.DB, out io.Writer, lateOnly bool) error {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var leader bool
	if err = tx.QueryRowContext(ctx, `SELECT pg_try_advisory_xact_lock(hashtextextended('billing-hold-statement-report',0))`).Scan(&leader); err != nil {
		return err
	}
	if !leader {
		return errors.New("a statement reconciliation is already running")
	}
	var uid int64
	var id uuid.UUID
	cutoff := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Microsecond)
	counts := map[string]int{}
	total := 0
	enc := json.NewEncoder(out)
	for !lateOnly {
		rows, err := queryHoldBatchRows(ctx, tx, scanHoldSQL, uid, cutoff, id)
		if err != nil {
			return err
		}
		more := len(rows) > 100
		if more {
			rows = rows[:100]
		}
		for _, row := range rows {
			status := row.ProviderCheck
			if status == "" {
				status = "no_match"
			}
			counts[status]++
			total++
			if err = enc.Encode(map[string]any{"type": "hold", "user_id": row.UserID, "reservation_id": row.ReservationID,
				"amount_usd": row.AmountUSD, "statement": status, "disposition": row.Disposition, "diagnosis": row.Diagnosis, "exception_kind": row.ExceptionKind, "conflict_reason": row.ConflictReason, "attempts": row.Attempts}); err != nil {
				return err
			}
		}
		if !more {
			break
		}
		last := rows[len(rows)-1]
		uid = last.UserID
		id, err = uuid.Parse(last.ReservationID)
		if err != nil {
			return err
		}
	}
	late, err := writeLateCharges(ctx, tx, enc)
	if err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	return enc.Encode(map[string]any{"type": "summary", "before": cutoff, "total": total, "by_statement": counts, "late_charges": late})
}

// Select the receipt page before expanding its evidence. The CLI streams all
// receipts under its existing read-only repeatable-read snapshot.
const lateChargeSQL = `SELECT c.user_id,c.reservation_id,c.amount_usd,c.source,c.released_at,c.detected_at,
      (SELECT jsonb_agg(jsonb_build_object('account_id',e.account_id,'upstream_request_id',e.upstream_request_id,
           'evidence_ref',e.evidence_ref,'imported_at',e.imported_at) ORDER BY e.account_id,e.upstream_request_id,e.evidence_ref)
       FROM billing_hold_release_links l JOIN billing_hold_provider_evidence e USING(account_id,upstream_request_id)
       WHERE e.verdict='billed' AND l.user_id=c.user_id AND l.reservation_id=c.reservation_id)
 FROM billing_hold_late_charges c ORDER BY c.detected_at DESC,c.user_id,c.reservation_id`

func readLateCharges(ctx context.Context, q sqlQueryer, offset int, visit func(service.LateHoldCharge) error) error {
	query := lateChargeSQL
	var args []any
	if offset >= 0 {
		query += " LIMIT 21 OFFSET $1"
		args = []any{offset}
	}
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		row := service.LateHoldCharge{Type: "late_charge"}
		var evidence []byte
		if err = rows.Scan(&row.UserID, &row.ReservationID, &row.ReleasedUSD, &row.Source, &row.ReleasedAt, &row.DetectedAt, &evidence); err != nil {
			return err
		}
		if len(evidence) == 0 {
			return errors.New("late charge missing provider evidence")
		}
		row.Attempts = json.RawMessage(evidence)
		if err = visit(row); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (r *userRepository) ListLateHoldCharges(ctx context.Context, offset int) ([]service.LateHoldCharge, error) {
	if offset < 0 {
		return nil, errors.New("invalid late charge offset")
	}
	result := []service.LateHoldCharge{}
	err := readLateCharges(ctx, r.sql, offset, func(row service.LateHoldCharge) error { result = append(result, row); return nil })
	return result, err
}

func writeLateCharges(ctx context.Context, tx *sql.Tx, enc *json.Encoder) (int, error) {
	n := 0
	err := readLateCharges(ctx, tx, -1, func(row service.LateHoldCharge) error { n++; return enc.Encode(row) })
	return n, err
}
