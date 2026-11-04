package repository

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/stretchr/testify/require"
)

func TestBillingCenterFinancialReviewPostgres(t *testing.T) {
	db := monitoringTestDB(t)
	ctx := context.Background()
	now := time.Now().UTC()
	_, err := db.Exec(`
		CREATE TABLE ops_billing_recording_gaps(
			instance_id TEXT PRIMARY KEY, missed_count BIGINT NOT NULL, acknowledged_count BIGINT NOT NULL DEFAULT 0,
			first_missed_at TIMESTAMPTZ NOT NULL, last_missed_at TIMESTAMPTZ NOT NULL
		);
		INSERT INTO ops_billing_reconciliation_snapshot
		    (id,checked_at,window_start,window_end,missing_usage_logs,amount_mismatches,scanned,truncated)
		VALUES (1,NOW(),NOW()-INTERVAL '24 hours',NOW()-INTERVAL '2 minutes',0,1,1,false);
		INSERT INTO ops_billing_reconciliation_findings
		    (settlement_id,request_id,kind,expected_cost,actual_cost,first_seen_at,last_seen_at)
		VALUES (100,'micro-variance','amount_mismatch',0.04891967,0.04891968,NOW(),NOW());
	`)
	require.NoError(t, err)
	migration, err := migrations.FS.ReadFile("288_ops_billing_center.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(migration))
	require.NoError(t, err)

	repo := &opsRepository{db: db}
	findings, err := repo.ListBillingCenterFindings(ctx, service.OpsBillingFindingFilter{
		Page: 1, PageSize: 20, State: "open",
	})
	require.NoError(t, err)
	require.EqualValues(t, 1, findings.Total)
	require.Len(t, findings.Items, 1)
	require.Equal(t, "micro_variance", findings.Items[0].Classification)
	require.Equal(t, "-0.00000001", *findings.Items[0].Difference)

	summary, err := repo.GetBillingCenterSummary(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 1, summary.MicroVariances)
	require.Equal(t, "0", summary.ManuallyConfirmedLossUSD)
	require.EqualValues(t, 0, summary.ConfirmedReviewCount)

	confirmed := service.OpsBillingReviewInput{
		State: "confirmed_loss", Note: "External billing receipt reviewed", EvidenceRef: "receipt-123",
		ConfirmedLossUSD: "1.25000000", RecoveredUSD: "0.25000000",
	}
	require.NoError(t, repo.InsertBillingCenterReview(ctx, findings.Items[0].ID, 99, confirmed))
	require.NoError(t, repo.InsertBillingCenterReview(ctx, findings.Items[0].ID, 99, confirmed))
	summary, err = repo.GetBillingCenterSummary(ctx)
	require.NoError(t, err)
	require.Equal(t, "1.25000000", summary.ManuallyConfirmedLossUSD)
	require.Equal(t, "0.25000000", summary.ManuallyRecordedRecoveryUSD)
	require.Equal(t, "1.00000000", summary.ManuallyUnrecoveredLossUSD)
	require.EqualValues(t, 1, summary.ConfirmedReviewCount, "latest review per finding prevents double counting")

	history, err := repo.ListBillingCenterReviewHistory(ctx, 1, 20)
	require.NoError(t, err)
	require.EqualValues(t, 2, history.Total)
	require.Equal(t, "micro-variance", history.Items[0].RequestID)

	noLoss := service.OpsBillingReviewInput{
		State: "no_financial_loss", Note: "Receipt rechecked; no loss", ConfirmedLossUSD: "0", RecoveredUSD: "0",
	}
	require.NoError(t, repo.InsertBillingCenterReview(ctx, findings.Items[0].ID, 99, noLoss))
	summary, err = repo.GetBillingCenterSummary(ctx)
	require.NoError(t, err)
	require.Equal(t, "0", summary.ManuallyConfirmedLossUSD)
	require.EqualValues(t, 0, summary.ConfirmedReviewCount)
	require.WithinDuration(t, now, *summary.CheckedAt, 2*time.Minute)
}
