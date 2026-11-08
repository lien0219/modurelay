package repository

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/billingpool"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

func billingReconciliationBatchSize() int {
	n, err := strconv.Atoi(os.Getenv("OPS_BILLING_RECONCILIATION_BATCH_SIZE"))
	if err != nil || n <= 0 {
		return 1000
	}
	return min(max(n, 100), opsBillingReconciliationLimit)
}

// Both forward scanning and old findings require immutable composite evidence.
// A legacy archive without a settlement ID can recover a finding only when its
// stored API key and fingerprint match; a request ID alone is never proof.
const reconcileBillingUsageSQL = `
WITH fresh AS MATERIALIZED (
 SELECT * FROM (
  SELECT id,created_at FROM usage_billing_dedup
  WHERE (expected_usage_cost IS NOT NULL OR observation_instance_id IS NOT NULL)
   AND (created_at,id)>($1,$2) AND created_at<$3
  UNION ALL
  SELECT settlement_id AS id,created_at FROM usage_billing_dedup_archive
  WHERE settlement_id IS NOT NULL AND (expected_usage_cost IS NOT NULL OR observation_instance_id IS NOT NULL)
   AND (created_at,settlement_id)>($1,$2) AND created_at<$3
 ) d ORDER BY created_at,id LIMIT $4
), pending AS MATERIALIZED (
 SELECT settlement_id AS id,request_id,api_key_id,request_fingerprint
 FROM ops_billing_reconciliation_findings WHERE resolved_at IS NULL
 ORDER BY last_seen_at,id LIMIT $4
), fresh_selected AS MATERIALIZED (
 SELECT * FROM fresh ORDER BY created_at,id LIMIT $5
), selected AS MATERIALIZED (
 SELECT id FROM fresh_selected UNION SELECT id FROM (SELECT id FROM pending LIMIT $5) p
), evidence AS MATERIALIZED (
 SELECT s.id,d.created_at,d.request_id,d.api_key_id,d.request_fingerprint,d.expected_usage_cost,
  d.observation_instance_id,d.observation_operation,d.observation_user_id,
  u.id AS usage_id,ROUND(u.actual_cost,8) AS actual_cost
 FROM selected s JOIN LATERAL (
  SELECT created_at,request_id,api_key_id,request_fingerprint,expected_usage_cost,
   observation_instance_id,observation_operation,observation_user_id
  FROM usage_billing_dedup WHERE id=s.id
  UNION ALL
  SELECT a.created_at,a.request_id,a.api_key_id,a.request_fingerprint,a.expected_usage_cost,
   a.observation_instance_id,a.observation_operation,a.observation_user_id
  FROM usage_billing_dedup_archive a WHERE a.settlement_id=s.id
  UNION ALL
  SELECT a.created_at,a.request_id,a.api_key_id,a.request_fingerprint,a.expected_usage_cost,
   a.observation_instance_id,a.observation_operation,a.observation_user_id
  FROM pending p JOIN usage_billing_dedup_archive a ON a.request_id=p.request_id
   AND a.api_key_id=p.api_key_id AND a.request_fingerprint=p.request_fingerprint
  WHERE p.id=s.id AND a.settlement_id IS NULL
  LIMIT 1
 ) d ON TRUE LEFT JOIN usage_logs u ON u.request_id=d.request_id AND u.api_key_id=d.api_key_id
), violations AS (
 INSERT INTO ops_billing_reconciliation_findings
  (settlement_id,request_id,api_key_id,request_fingerprint,kind,expected_cost,actual_cost,first_seen_at,last_seen_at)
 SELECT id,request_id,api_key_id,request_fingerprint,
  CASE WHEN usage_id IS NULL THEN 'missing_usage_log' ELSE 'amount_mismatch' END,
  expected_usage_cost,actual_cost,$6,$6 FROM evidence
 WHERE expected_usage_cost IS NOT NULL AND (usage_id IS NULL OR actual_cost IS DISTINCT FROM expected_usage_cost)
 ON CONFLICT(settlement_id) DO UPDATE SET kind=EXCLUDED.kind,actual_cost=EXCLUDED.actual_cost,
  api_key_id=EXCLUDED.api_key_id,request_fingerprint=EXCLUDED.request_fingerprint,
  last_seen_at=EXCLUDED.last_seen_at,resolved_at=NULL RETURNING id
), recovered AS (
 UPDATE ops_billing_reconciliation_findings f SET resolved_at=$6,last_seen_at=$6
 FROM evidence e WHERE f.settlement_id=e.id AND f.resolved_at IS NULL
  AND e.usage_id IS NOT NULL AND e.actual_cost=e.expected_usage_cost RETURNING f.id
), observers AS (
 INSERT INTO ops_billing_recording_gaps(instance_id,missed_count,first_missed_at,last_missed_at,observer_heartbeat_at)
 SELECT observation_instance_id,0,MIN(created_at),MAX(created_at),MAX(created_at) FROM evidence
 WHERE observation_instance_id IS NOT NULL GROUP BY observation_instance_id
 ON CONFLICT(instance_id) DO NOTHING
), restored AS (
 INSERT INTO ops_billing_intents(request_id,api_key_id,request_fingerprint,operation,user_id,payload,state)
 SELECT request_id,api_key_id,request_fingerprint,observation_operation,observation_user_id,'{}'::jsonb,'committed'
 FROM evidence WHERE observation_instance_id IS NOT NULL AND observation_user_id>0
  AND observation_operation IN ('usage','image_reserve','image_capture','image_release')
 ON CONFLICT(request_id,api_key_id,operation,request_fingerprint) DO NOTHING RETURNING id
), restored_tasks AS (
 INSERT INTO ops_billing_compensation_outbox(intent_id,state,checked_at,resolved_at)
 SELECT id,'resolved',$6,$6 FROM restored ON CONFLICT(intent_id) DO NOTHING RETURNING id
), audit AS (
 INSERT INTO ops_billing_operation_audit(outbox_id,action) SELECT id,'recovered_from_settlement' FROM restored_tasks
)
SELECT (SELECT COUNT(*) FROM fresh),(SELECT COUNT(*) FROM pending),
 (SELECT created_at FROM fresh_selected ORDER BY created_at DESC,id DESC LIMIT 1),
 (SELECT id FROM fresh_selected ORDER BY created_at DESC,id DESC LIMIT 1),
 (SELECT COUNT(*) FROM recovered)+(SELECT COUNT(*) FROM restored)`

type billingProgress struct {
	checked, cursor                  sql.NullTime
	start                            time.Time
	id, scannedTotal, recoveredTotal int64
	batch                            int
	backlog                          bool
}

func (r *opsRepository) ReconcileBillingUsage(ctx context.Context, now time.Time) error {
	_, err := r.reconcileBillingRound(ctx, now, true)
	return err
}
func (r *opsRepository) RunBillingReconciliation(ctx context.Context, now time.Time) (*service.OpsBillingReconciliationRun, error) {
	return r.reconcileBillingRound(ctx, now, false)
}

// Instance metrics are read from atomics; scrapes never query PostgreSQL.
func (r *opsRepository) BillingReconciliationCounters() map[string]float64 {
	return map[string]float64{
		"modurelay_billing_reconciliation_backlog":          float64(reconciliationBacklog.Load()),
		"modurelay_billing_reconciliation_lag_seconds":      float64(reconciliationLag.Load()) / float64(time.Second),
		"modurelay_billing_reconciliation_scanned_total":    float64(reconciliationScanned.Load()),
		"modurelay_billing_reconciliation_duration_seconds": float64(reconciliationDuration.Load()) / float64(time.Second),
		"modurelay_billing_reconciliation_errors_total":     float64(reconciliationErrors.Load()),
		"modurelay_billing_reconciliation_recovery_total":   float64(reconciliationRecovered.Load()),
	}
}

var reconciliationScanned atomic.Int64
var reconciliationRecovered atomic.Int64
var reconciliationErrors atomic.Int64
var reconciliationDuration atomic.Int64
var reconciliationLag atomic.Int64
var reconciliationBacklog atomic.Int64

func (r *opsRepository) reconcileBillingRound(ctx context.Context, now time.Time, force bool) (run *service.OpsBillingReconciliationRun, err error) {
	started := time.Now()
	defer func() {
		if run != nil && run.Skipped {
			return
		}
		reconciliationDuration.Store(time.Since(started).Nanoseconds())
		if err != nil {
			reconciliationErrors.Add(1)
		}
	}()
	stats := r.db.Stats()
	if !force && stats.MaxOpenConnections > 1 && stats.InUse*5 >= stats.MaxOpenConnections*4 {
		return &service.OpsBillingReconciliationRun{Skipped: true, SkipReason: "database_busy"}, nil
	}
	if force {
		r.FlushBillingRecordingGaps(ctx)
	}
	parentCtx := ctx
	ctx, cancel := context.WithTimeout(parentCtx, 2*time.Second)
	defer cancel()
	tx, err := billingpool.PoolFor(r.db).BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	var locked bool
	if err = tx.QueryRowContext(ctx, "SELECT pg_try_advisory_xact_lock(273002)").Scan(&locked); err != nil {
		return nil, err
	}
	if !locked {
		return &service.OpsBillingReconciliationRun{Skipped: true, SkipReason: "lock_held"}, nil
	}
	if _, err = tx.ExecContext(ctx, `SET LOCAL lock_timeout='100ms'; SET LOCAL statement_timeout='1500ms'`); err != nil {
		return nil, err
	}
	end := now.Add(-2 * time.Minute)
	progress := billingProgress{start: end.Add(-24 * time.Hour), batch: billingReconciliationBatchSize()}
	err = tx.QueryRowContext(ctx, `SELECT checked_at,window_start,cursor_created_at,cursor_id,scanned_total,recovered_total,batch_size,backlog
 FROM ops_billing_reconciliation_snapshot WHERE id=1`).Scan(&progress.checked, &progress.start, &progress.cursor, &progress.id, &progress.scannedTotal, &progress.recoveredTotal, &progress.batch, &progress.backlog)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if !force && progress.checked.Valid && now.Sub(progress.checked.Time) < 15*time.Second && !progress.backlog {
		return &service.OpsBillingReconciliationRun{Skipped: true, SkipReason: "recently_completed"}, nil
	}
	progress.batch = min(max(progress.batch, 100), opsBillingReconciliationLimit)
	if force {
		progress.batch = billingReconciliationBatchSize()
	}
	cursorAt := progress.start
	if progress.cursor.Valid {
		cursorAt = progress.cursor.Time
	}
	// NOW() is the transaction start time. Never pass a live older transaction
	// that may still publish a settlement after this snapshot.
	if err = tx.QueryRowContext(ctx, `SELECT LEAST($1::timestamptz,COALESCE(MIN(xact_start),$1::timestamptz))
 FROM pg_stat_activity WHERE datname=current_database() AND pid<>pg_backend_pid()
 AND backend_type='client backend' AND xact_start IS NOT NULL`, end).Scan(&end); err != nil {
		return nil, err
	}
	var scanned, pending, recovered int64
	var lastAt sql.NullTime
	var lastID sql.NullInt64
	if err = tx.QueryRowContext(ctx, reconcileBillingUsageSQL, cursorAt, progress.id, end, progress.batch+1, progress.batch, now).
		Scan(&scanned, &pending, &lastAt, &lastID, &recovered); err != nil {
		return nil, err
	}
	backlog := scanned > int64(progress.batch) || pending > int64(progress.batch)
	if lastAt.Valid && lastID.Valid {
		cursorAt, progress.id = lastAt.Time, lastID.Int64
	}
	safeCursor := end.Add(-time.Minute)
	// If the upper bound moved behind the persisted cursor because an older
	// transaction is still open, rewind with an overlap. A row returned by this
	// pass is a stronger forward cursor and must be preserved.
	if !lastAt.Valid && safeCursor.Before(cursorAt) {
		cursorAt, progress.id = safeCursor, 0
	} else if scanned <= int64(progress.batch) && safeCursor.After(cursorAt) {
		cursorAt, progress.id = safeCursor, 0
	}
	var missing, mismatched int64
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FILTER(WHERE kind='missing_usage_log'),COUNT(*) FILTER(WHERE kind='amount_mismatch')
 FROM ops_billing_reconciliation_findings WHERE resolved_at IS NULL`).Scan(&missing, &mismatched); err != nil {
		return nil, err
	}
	var archiveIncomplete bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM usage_billing_dedup_archive
 WHERE expected_usage_cost IS NOT NULL AND settlement_id IS NULL AND created_at>=$1 AND created_at<$2)`, progress.start, end).Scan(&archiveIncomplete); err != nil {
		return nil, err
	}
	lag := max(0, now.Add(-3*time.Minute).Sub(cursorAt).Seconds())
	processed := min(scanned, int64(progress.batch))
	nextBatch := progress.batch
	if time.Since(started) > 500*time.Millisecond || r.db.Stats().WaitCount > stats.WaitCount {
		nextBatch = max(100, progress.batch/2)
	} else if backlog && time.Since(started) < 100*time.Millisecond {
		nextBatch = min(opsBillingReconciliationLimit, progress.batch*2)
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO ops_billing_reconciliation_snapshot
 (id,checked_at,window_start,window_end,missing_usage_logs,amount_mismatches,scanned,truncated,cursor_created_at,cursor_id,
 backlog,lag_seconds,scanned_total,recovered_total,batch_size,archive_coverage_incomplete)
 VALUES(1,$1,$2,$3,$4,$5,$6,$7,$8,$9,$7,$10,$11,$12,$13,$14)
 ON CONFLICT(id) DO UPDATE SET checked_at=EXCLUDED.checked_at,window_start=EXCLUDED.window_start,window_end=EXCLUDED.window_end,
 missing_usage_logs=EXCLUDED.missing_usage_logs,amount_mismatches=EXCLUDED.amount_mismatches,scanned=EXCLUDED.scanned,
 truncated=EXCLUDED.truncated,cursor_created_at=EXCLUDED.cursor_created_at,cursor_id=EXCLUDED.cursor_id,
 backlog=EXCLUDED.backlog,lag_seconds=EXCLUDED.lag_seconds,scanned_total=EXCLUDED.scanned_total,recovered_total=EXCLUDED.recovered_total,
 batch_size=EXCLUDED.batch_size,archive_coverage_incomplete=EXCLUDED.archive_coverage_incomplete`,
		now, progress.start, end, missing, mismatched, processed, backlog, cursorAt, progress.id, lag, progress.scannedTotal+processed, progress.recoveredTotal+recovered, nextBatch, archiveIncomplete)
	if err != nil {
		return nil, err
	}
	if err = r.reconcileBillingOperations(ctx, tx, now); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	reconciliationScanned.Add(processed)
	reconciliationRecovered.Add(recovered)
	reconciliationLag.Store(int64(lag * float64(time.Second)))
	if backlog {
		reconciliationBacklog.Store(1)
	} else {
		reconciliationBacklog.Store(0)
	}
	result := &service.OpsBillingReconciliation{CheckedAt: &now, Scanned: processed, Truncated: backlog, Backlog: backlog,
		LagSeconds: lag, ScannedTotal: progress.scannedTotal + processed, RecoveredTotal: progress.recoveredTotal + recovered,
		CursorCreatedAt: &cursorAt, CursorID: progress.id, BatchSize: nextBatch, MissingUsageLogs: &missing, AmountMismatches: &mismatched,
		ArchiveCoverageIncomplete: archiveIncomplete, OperationalState: "Unknown"}
	var incomplete bool
	// The transaction has already committed. Use the caller's remaining
	// lifecycle budget for this read instead of the two-second transaction
	// deadline, so a slow post-commit snapshot lookup cannot report a committed
	// reconciliation as failed.
	snapshotCtx, snapshotCancel := context.WithTimeout(parentCtx, time.Second)
	err = billingpool.PoolFor(r.db).QueryRowContext(snapshotCtx, `SELECT checked_at,coverage_incomplete FROM ops_billing_operational_snapshot WHERE id=1`).Scan(&result.OperationalCheckedAt, &incomplete)
	snapshotCancel()
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	} else if err != nil {
		return nil, err
	}
	if !incomplete && result.OperationalCheckedAt != nil {
		result.OperationalState = "Available"
	}
	return &service.OpsBillingReconciliationRun{Snapshot: result}, nil
}
