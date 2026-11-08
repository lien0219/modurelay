package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// Health reads only the snapshots and an indexed gap count. The original
// monitoring endpoint remains unchanged for API compatibility.
func (r *opsRepository) GetBillingCenterHealth(ctx context.Context) (*service.OpsBillingCenterHealth, error) {
	result := &service.OpsBillingCenterHealth{State: "Unknown", OperationalState: "Unknown"}
	err := r.db.QueryRowContext(ctx, `SELECT checked_at,window_start,window_end,scanned,truncated,missing_usage_logs,amount_mismatches,
 backlog,lag_seconds,scanned_total,recovered_total,cursor_created_at,cursor_id,batch_size,archive_coverage_incomplete
		FROM ops_billing_reconciliation_snapshot WHERE id=1`).Scan(
		&result.CheckedAt, &result.WindowStart, &result.WindowEnd, &result.Scanned,
		&result.Truncated, &result.MissingUsageLogs, &result.AmountMismatches,
		&result.Backlog, &result.LagSeconds, &result.ScannedTotal, &result.RecoveredTotal, &result.CursorCreatedAt, &result.CursorID, &result.BatchSize, &result.ArchiveCoverageIncomplete)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	var coverageIncomplete bool
	err = r.db.QueryRowContext(ctx, `SELECT checked_at,failed_settlements,compensation_backlog,
		ledger_mismatches,coverage_incomplete FROM ops_billing_operational_snapshot WHERE id=1`).Scan(
		&result.OperationalCheckedAt, &result.FailedSettlements, &result.CompensationBacklog,
		&result.LedgerMismatches, &coverageIncomplete)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if coverageIncomplete {
		result.OperationalState = "Unknown"
		result.OperationalReason = "coverage_incomplete"
	} else if err == nil {
		result.OperationalState = "Available"
	}
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM ops_billing_recording_gaps
		WHERE missed_count>acknowledged_count OR (observer_heartbeat_at<NOW()-INTERVAL '3 minutes'
 AND observer_stopped_at IS NULL AND (coverage_reviewed_at IS NULL OR coverage_reviewed_at<observer_heartbeat_at+INTERVAL '3 minutes'))`).Scan(&result.UnacknowledgedGapCount); err != nil {
		return nil, err
	}
	return result, nil
}
