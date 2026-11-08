package repository

import (
	"context"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

const billingCoverageUnknownSQL = `COALESCE(observer_heartbeat_at<NOW()-INTERVAL '3 minutes'
 AND observer_stopped_at IS NULL
 AND (coverage_reviewed_at IS NULL OR coverage_reviewed_at<observer_heartbeat_at+INTERVAL '3 minutes'),FALSE)`

const billingGapHistoryWhereSQL = `missed_count>0 OR coverage_reviewed_at IS NOT NULL OR (` + billingCoverageUnknownSQL + `)`

// Counts are exact across all matching rows; pages are bounded and sorted
// deterministically. No changes to settlements, balances, or old endpoints.
func (r *opsRepository) ListBillingCenterLedgerFindings(ctx context.Context, page, size int) (*service.OpsBillingLedgerPage, error) {
	out := &service.OpsBillingLedgerPage{
		Items: []service.OpsAccountLedgerFinding{}, Page: page, PageSize: size,
	}
	if err := r.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM ops_account_ledger_heads WHERE mismatch").Scan(&out.Total); err != nil {
		return nil, err
	}
	rows, err := r.db.QueryContext(ctx, `SELECT account_type,account_id,field,opening_amount::text,
		expected_amount::text,actual_amount::text FROM ops_account_ledger_heads
		WHERE mismatch ORDER BY account_type,account_id,field LIMIT $1 OFFSET $2`,
		size, (page-1)*size)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var item service.OpsAccountLedgerFinding
		if err := rows.Scan(&item.AccountType, &item.AccountID, &item.Field,
			&item.OpeningAmount, &item.ExpectedAmount, &item.ActualAmount); err != nil {
			return nil, err
		}
		out.Items = append(out.Items, item)
	}
	return out, rows.Err()
}

func (r *opsRepository) ListBillingCenterRecordingGaps(ctx context.Context, page, size int) (*service.OpsBillingGapPage, error) {
	out := &service.OpsBillingGapPage{
		Items: []service.OpsBillingRecordingGap{}, Page: page, PageSize: size,
	}
	if err := r.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM ops_billing_recording_gaps WHERE "+billingGapHistoryWhereSQL).Scan(&out.Total); err != nil {
		return nil, err
	}
	rows, err := r.db.QueryContext(ctx, `SELECT instance_id,missed_count,acknowledged_count,
		first_missed_at,last_missed_at,`+billingCoverageUnknownSQL+` AS coverage_unknown
        FROM ops_billing_recording_gaps WHERE `+billingGapHistoryWhereSQL+`
		ORDER BY (missed_count > acknowledged_count OR (`+billingCoverageUnknownSQL+`)) DESC,last_missed_at DESC,instance_id
		LIMIT $1 OFFSET $2`, size, (page-1)*size)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var item service.OpsBillingRecordingGap
		if err := rows.Scan(&item.InstanceID, &item.MissedCount, &item.AcknowledgedCount,
			&item.FirstMissedAt, &item.LastMissedAt, &item.CoverageUnknown); err != nil {
			return nil, err
		}
		out.Items = append(out.Items, item)
	}
	return out, rows.Err()
}
