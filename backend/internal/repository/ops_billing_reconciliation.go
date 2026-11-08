package repository

import (
	"context"
	"database/sql"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// Bounded to protect the primary database. An incomplete scan explicitly
// produces Unknown; it cannot close alerts or claim that billing is healthy.
const opsBillingReconciliationLimit = 10000

func (r *opsRepository) GetBillingReconciliation(ctx context.Context) (*service.OpsBillingReconciliation, error) {
	result := &service.OpsBillingReconciliation{State: "Unknown", Findings: []service.OpsBillingFinding{}}
	err := r.db.QueryRowContext(ctx, `SELECT checked_at, window_start, window_end, missing_usage_logs,
        amount_mismatches, scanned, truncated,backlog,lag_seconds,scanned_total,recovered_total,cursor_created_at,cursor_id,batch_size,archive_coverage_incomplete FROM ops_billing_reconciliation_snapshot WHERE id = 1`).
		Scan(&result.CheckedAt, &result.WindowStart, &result.WindowEnd, &result.MissingUsageLogs,
			&result.AmountMismatches, &result.Scanned, &result.Truncated, &result.Backlog, &result.LagSeconds, &result.ScannedTotal, &result.RecoveredTotal, &result.CursorCreatedAt, &result.CursorID, &result.BatchSize, &result.ArchiveCoverageIncomplete)
	if err == sql.ErrNoRows {
		return result, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := r.db.QueryContext(ctx, `SELECT id, settlement_id, request_id, kind, expected_cost::text,
        actual_cost::text, first_seen_at, last_seen_at, resolved_at
        FROM ops_billing_reconciliation_findings ORDER BY (resolved_at IS NULL) DESC, last_seen_at DESC, id DESC LIMIT 100`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var finding service.OpsBillingFinding
		if err = rows.Scan(&finding.ID, &finding.SettlementID, &finding.RequestID, &finding.Kind,
			&finding.ExpectedCost, &finding.ActualCost, &finding.FirstSeenAt, &finding.LastSeenAt, &finding.ResolvedAt); err != nil {
			return nil, err
		}
		result.Findings = append(result.Findings, finding)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if err = rows.Close(); err != nil {
		return nil, err
	}
	if err = r.readBillingOperations(ctx, result); err != nil {
		return nil, err
	}
	return result, nil
}
