package cryptorecharge

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"time"
)

var errOKXHistoryPending = errors.New("OKX deposit history scan will continue in the next cycle")

type okxScanProgress struct {
	revision       int64
	covered        sql.NullTime
	overlapThrough sql.NullTime
	started        sql.NullTime
	cutoff         sql.NullTime
	cursorMS       int64
	catchupPending bool
}

func (s store) okxProgress(ctx context.Context, scope string) (okxScanProgress, error) {
	var p okxScanProgress
	err := s.db.QueryRowContext(ctx, `SELECT revision,covered_through,overlap_through,scan_started_at,scan_cutoff,cursor_ms,catchup_pending
		FROM crypto_recharge_okx_scan_progress WHERE scope=$1`, scope).
		Scan(&p.revision, &p.covered, &p.overlapThrough, &p.started, &p.cutoff, &p.cursorMS, &p.catchupPending)
	if errors.Is(err, sql.ErrNoRows) {
		return p, nil
	}
	return p, err
}

func (s store) saveOKXBatch(ctx context.Context, scope string, p okxScanProgress, receipts []deposit) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	// Store the page and its cursor atomically. A stale worker cannot commit
	// receipts or overwrite progress after another worker has moved ahead.
	res, err := tx.ExecContext(ctx, `INSERT INTO crypto_recharge_okx_scan_progress AS current
		(scope,revision,covered_through,overlap_through,scan_started_at,scan_cutoff,cursor_ms,catchup_pending)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8)
		ON CONFLICT (scope) DO UPDATE SET revision=excluded.revision,covered_through=excluded.covered_through,
			overlap_through=excluded.overlap_through,scan_started_at=excluded.scan_started_at,scan_cutoff=excluded.scan_cutoff,
			cursor_ms=excluded.cursor_ms,catchup_pending=excluded.catchup_pending
		WHERE current.revision=excluded.revision-1`, scope, p.revision+1, p.covered, p.overlapThrough, p.started, p.cutoff, p.cursorMS, p.catchupPending)
	if err := changedOne(res, err); err != nil {
		return err
	}
	if err := recordOKXDeposits(ctx, tx, receipts); err != nil {
		return err
	}
	return tx.Commit()
}

func (s store) collectOKXDeposits(ctx context.Context, source *sources, pool []string, poolSince time.Time) error {
	now := source.now().UTC()
	tracked, initialCutoff, err := s.trackedAddresses(ctx, pool, poolSince, now)
	if err != nil || len(tracked) == 0 {
		return err
	}
	// Changing the account, profile assignment, or monitored addresses can
	// change which receipts were visible. Start fresh for that scope.
	key := fmt.Sprintf("%q %q %q %q", s.profileID.UUID.String(), source.okx.host, source.okx.key, slices.Sorted(maps.Keys(tracked)))
	scope := fmt.Sprintf("%x", sha256.Sum256([]byte(key)))
	progress, err := s.okxProgress(ctx, scope)
	if err != nil {
		return err
	}
	resumed := progress.cursorMS != 0
	if !resumed {
		cutoff := initialCutoff
		if progress.covered.Valid {
			cutoff = progress.covered.Time
			if !progress.catchupPending {
				if progress.overlapThrough.Valid {
					cutoff = progress.overlapThrough.Time
				}
				cutoff = cutoff.Add(-okxPreOrderOverlap)
			}
		}
		progress.started = sql.NullTime{Time: now, Valid: true}
		progress.cutoff = sql.NullTime{Time: cutoff, Valid: !cutoff.IsZero()}
	}
	cutoff, receiptSince := progress.cutoff.Time, progress.cutoff.Time
	if progress.catchupPending {
		// Each catch-up starts where the completed scan left off. Keep
		// overlapping receipts visible on the way across that boundary.
		receiptSince = cutoff.Add(-okxPreOrderOverlap)
	}
	// Reserve part of the worker deadline to commit progress on slow links.
	scanCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	receipts, nextCursor, scanErr := source.scanDeposits(scanCtx, tracked, cutoff, receiptSince, progress.cursorMS)
	cancel()
	if scanErr != nil && (nextCursor == 0 || nextCursor == progress.cursorMS) {
		return scanErr
	}
	progress.cursorMS = nextCursor
	if nextCursor == 0 {
		// The start of the scan, with an overlap on the next run, is the
		// safe frontier. A deposit may arrive while this batch is running.
		if !progress.covered.Valid || progress.started.Time.After(progress.covered.Time) {
			progress.covered = progress.started
		}
		// Only a full overlapping scan can move the rescan window. A
		// catch-up may have skipped older records that just became visible.
		if !progress.catchupPending {
			progress.overlapThrough = progress.covered
		}
		progress.started, progress.cutoff = sql.NullTime{}, sql.NullTime{}
		progress.catchupPending = resumed
	}
	if err := s.saveOKXBatch(ctx, scope, progress, receipts); err != nil {
		return err
	}
	if scanErr != nil {
		return scanErr
	}
	if nextCursor != 0 || progress.catchupPending {
		// After resuming an older scan, cover the head again before settling.
		return errOKXHistoryPending
	}
	return s.refreshOldOKXDeposits(ctx, source, cutoff)
}

func (s store) refreshOldOKXDeposits(ctx context.Context, source *sources, cutoff time.Time) error {
	if cutoff.IsZero() {
		return nil
	}
	// OKX confirmation state can change while the original timestamp stays
	// fixed. Look at the recorded timestamp of older pending receipts.
	rows, err := s.db.QueryContext(ctx, `SELECT d.deposit_id,d.address,d.received_at
		FROM crypto_recharge_orders o JOIN crypto_recharge_deposits d ON d.address=o.address
		WHERE o.profile_id IS NOT DISTINCT FROM $1::uuid AND o.status IN ('pending','expired','confirming')
			AND d.provider_state IN ('0','1') AND d.received_at<$2
		ORDER BY d.state_checked_at NULLS FIRST,d.received_at,d.deposit_id LIMIT 8`, s.profileID, cutoff)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	var pending []deposit
	for rows.Next() {
		var d deposit
		if err := rows.Scan(&d.ID, &d.Address, &d.Time); err != nil {
			return err
		}
		pending = append(pending, d)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	_ = rows.Close()
	lookup, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	for _, d := range pending {
		if lookup.Err() != nil {
			break
		}
		if _, err := s.db.ExecContext(ctx, `UPDATE crypto_recharge_deposits SET state_checked_at=clock_timestamp() WHERE deposit_id=$1`, d.ID); err != nil {
			return err
		}
		receipts, cursor, err := source.scanDeposits(lookup, map[string]bool{d.Address: true}, d.Time, d.Time, d.Time.UnixMilli())
		if err != nil || cursor != 0 {
			slog.Warn("chain recharge: older OKX confirmation needs another lookup")
			continue
		}
		if err := s.recordDeposits(ctx, receipts); err != nil {
			return err
		}
	}
	return ctx.Err()
}
