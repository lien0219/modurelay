package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

// Commit the positive proof separately from cleanup. A lost response, crash
// or wallet lock after this commit cannot strand funds permanently. Never
// reconstruct evidence from age, absence of a job, a 499 or the last retry.
func (r *userRepository) saveReleaseProof(ctx context.Context, userID int64, ids []string, kind string, keys ...service.HoldProofKeys) error {
	if len(ids) == 0 || len(ids) > service.DurableAdaptiveBalanceBatchMaxItems || userID <= 0 || (kind != "never_sent" && kind != "all_rejected") {
		return errors.New("invalid release evidence")
	}
	if len(keys) > 0 && len(keys) != len(ids) {
		return errors.New("invalid proof correlation count")
	}
	bindings := make(map[string]service.HoldProofKeys, len(keys))
	for i, key := range keys {
		bindings[ids[i]] = key
	}
	raw, err := json.Marshal(bindings)
	if err != nil {
		return err
	}
	db, ok := r.sql.(*sql.DB)
	if !ok || db == nil {
		return errors.New("primary unavailable")
	}
	// The stored function validates a replay even if the first COMMIT was
	// acknowledged only by the database. Never retry a proof conflict.
	for attempt := 0; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return errors.Join(service.ErrHoldProofWriteInterrupted, err)
		}
		write, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		_, err := db.ExecContext(write, `SELECT modurelay_record_hold_proofs($1,$2::uuid[],$3,$4::jsonb)`, userID, pq.Array(ids), kind, string(raw))
		expired := write.Err() == context.DeadlineExceeded
		cancel()
		if err == nil || (!expired && !retryableHoldProof(err) && ctx.Err() == nil) {
			return err
		}
		if attempt >= 2 {
			return errors.Join(service.ErrHoldProofWriteInterrupted, err)
		}
		select {
		case <-ctx.Done():
			return errors.Join(service.ErrHoldProofWriteInterrupted, ctx.Err())
		case <-time.After(time.Duration(20<<attempt) * time.Millisecond):
		}
	}
}

func retryableHoldProof(err error) bool {
	var pg *pq.Error
	if errors.As(err, &pg) {
		switch pg.Code {
		case "40001", "40P01", "55P03", "53300", "57P01", "57P02", "57P03":
			return true
		}
		return pg.Code.Class() == "08"
	}
	var network net.Error
	return errors.Is(err, driver.ErrBadConn) || errors.Is(err, sql.ErrConnDone) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.As(err, &network)
}

func (r *userRepository) ReleaseProvenHolds(ctx context.Context, userID int64, ids []string, kind string, keys ...service.HoldProofKeys) error {
	if err := r.saveReleaseProof(ctx, userID, ids, kind, keys...); err != nil {
		return err
	}
	return r.proofReleases.submit(ctx, userID, ids, r.applyProofGroup)
}

// Claim a bounded slice using a lease. An interrupted sweep is picked up by
// any instance, and a busy wallet cannot starve the next wallet indefinitely.
func (r *userRepository) RecoverBalanceHolds(ctx context.Context) error {
	// Drain bursts without a permanent hot loop. Each claim still leases at
	// most 64 entries, and the worker deadline bounds the whole pass.
	var failures []error
	for range 8 {
		n, err := r.recoverHoldChunk(ctx)
		if err != nil {
			failures = append(failures, err)
		}
		if n < 64 || ctx.Err() != nil {
			break
		}
	}
	return errors.Join(failures...)
}

func (r *userRepository) recoverHoldChunk(ctx context.Context) (int, error) {
	rows, err := r.sql.QueryContext(ctx, `WITH due AS (
        SELECT user_id,reservation_id FROM billing_balance_release_proofs WHERE completed_at IS NULL AND conflict_at IS NULL AND next_check_at<=now()
          AND NOT EXISTS (SELECT 1 FROM billing_hold_recovery_pauses WHERE resumed_at IS NULL)
        ORDER BY next_check_at,user_id LIMIT 64 FOR UPDATE SKIP LOCKED
    ) UPDATE billing_balance_release_proofs p SET claims=p.claims+1, next_check_at=now()+interval '2 minutes'*least(8,1+p.claims/3) FROM due
    WHERE p.user_id=due.user_id AND p.reservation_id=due.reservation_id RETURNING p.user_id,p.reservation_id`)
	if err != nil {
		return 0, err
	}
	defer func() { _ = rows.Close() }()
	claimed := 0
	batches := make(map[int64][]string)
	for rows.Next() {
		var uid int64
		var id string
		if err = rows.Scan(&uid, &id); err != nil {
			return 0, err
		}
		claimed++
		batches[uid] = append(batches[uid], id)
	}
	if err = rows.Err(); err != nil {
		return 0, err
	}
	if err = rows.Close(); err != nil {
		return 0, err
	}
	var failures []error
	for uid, ids := range batches {
		if ctx.Err() != nil {
			return claimed, ctx.Err()
		}
		bounded, cancel := context.WithTimeout(ctx, time.Second)
		err = r.applyReleaseProofs(bounded, uid, ids, false)
		cancel()
		if err != nil {
			failures = append(failures, fmt.Errorf("wallet %d: %w", uid, err))
		}
	}
	return claimed, errors.Join(failures...)
}

var (
	errHoldQuarantined = errors.New("hold quarantined for billing evidence review")
	errHoldNotReleased = errors.New("hold release not confirmed")
)

func (r *userRepository) applyReleaseProofs(ctx context.Context, userID int64, ids []string, requireReleased bool) error {
	var outcome string
	if err := scanSingleRow(ctx, r.sql, `SELECT CASE WHEN EXISTS (SELECT 1 FROM billing_hold_recovery_pauses WHERE resumed_at IS NULL)
        THEN 'paused' ELSE modurelay_apply_hold_proofs($1,$2::uuid[]) END`, []any{userID, pq.Array(ids)}, &outcome); err != nil {
		var pg *pq.Error
		if !errors.As(err, &pg) || pg.Code != "23514" || pg.Constraint != "billing_hold_recovery_paused" {
			return err
		}
		outcome = "paused"
	}
	switch outcome {
	case "paused":
		if requireReleased {
			return service.ErrHoldRecoveryPaused
		}
		return nil
	case "released":
		return nil
	case "busy":
		return service.ErrDurableBalanceWalletLockBusy
	case "conflict":
		// A committed quarantine is a handled sweep result, not a release.
		if requireReleased {
			return errHoldQuarantined
		}
		return nil
	case "unconfirmed":
		// The sweeper may have completed absent or safe entries in a mixed
		// group. Ineligible live entries remain pending and visible to patrol.
		if !requireReleased {
			return nil
		}
	}
	return errHoldNotReleased
}
