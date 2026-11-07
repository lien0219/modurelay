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
		CREATE TABLE IF NOT EXISTS ops_billing_recording_gaps(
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

func TestBillingCenterFindingDetailUsesArchivedSettlementEvidenceAndCompositeUsageLogKeyPostgres(t *testing.T) {
	db := monitoringTestDB(t)
	ctx := context.Background()
	now := time.Now().UTC().Add(-10 * time.Minute)
	_, err := db.Exec(`
		ALTER TABLE usage_logs
			ADD COLUMN IF NOT EXISTS user_id BIGINT,
			ADD COLUMN IF NOT EXISTS account_id BIGINT,
			ADD COLUMN IF NOT EXISTS model TEXT,
			ADD COLUMN IF NOT EXISTS requested_model TEXT,
			ADD COLUMN IF NOT EXISTS upstream_model TEXT,
			ADD COLUMN IF NOT EXISTS input_tokens BIGINT,
			ADD COLUMN IF NOT EXISTS output_tokens BIGINT,
			ADD COLUMN IF NOT EXISTS cache_creation_tokens BIGINT,
			ADD COLUMN IF NOT EXISTS cache_read_tokens BIGINT,
			ADD COLUMN IF NOT EXISTS rate_multiplier TEXT,
			ADD COLUMN IF NOT EXISTS billing_type SMALLINT,
			ADD COLUMN IF NOT EXISTS account_stats_cost NUMERIC(20,8)
	`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO usage_billing_dedup_archive
		(request_id,api_key_id,request_fingerprint,created_at,expected_usage_cost,balance_cost,subscription_cost,settlement_id)
		VALUES ('archived-detail',42,'archive-fingerprint',$1,2.5,1.5,1.0,9001)`, now)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO ops_billing_reconciliation_findings
		(settlement_id,request_id,api_key_id,request_fingerprint,kind,expected_cost,first_seen_at,last_seen_at)
		VALUES (9001,'archived-detail',42,'archive-fingerprint','missing_usage_log',2.5,$1,$1)`, now)
	require.NoError(t, err)
	var findingID int64
	require.NoError(t, db.QueryRowContext(ctx, `SELECT id FROM ops_billing_reconciliation_findings WHERE settlement_id=9001`).Scan(&findingID))
	_, err = db.Exec(`
		INSERT INTO usage_logs
			(request_id,api_key_id,actual_cost,user_id,account_id,model,requested_model,upstream_model,input_tokens,output_tokens,cache_creation_tokens,cache_read_tokens,rate_multiplier,billing_type,account_stats_cost)
		VALUES
			('archived-detail',999,99,999,999,'wrong-model','wrong-requested','wrong-upstream',1,2,3,4,'9.0',9,99),
			('archived-detail',42,2.5,7,8,'archive-model','archive-requested','archive-upstream',11,13,17,19,'1.25',2,0.125)
	`)
	require.NoError(t, err)

	detail, err := (&opsRepository{db: db}).GetBillingCenterFinding(ctx, findingID)
	require.NoError(t, err)
	require.NotNil(t, detail.APIKeyID, "archived evidence must supply the composite usage-log key")
	require.NotNil(t, detail.UsageLogID, "matching usage log must be returned")
	require.Equal(t, int64(42), *detail.APIKeyID, "archived evidence must supply the composite usage-log key")
	require.Equal(t, int64(7), *detail.UserID)
	require.Equal(t, int64(8), *detail.AccountID)
	require.Equal(t, int64(42), *detail.APIKeyID)
	require.Equal(t, "archive-model", *detail.Model)
	require.Equal(t, int64(11), *detail.InputTokens)
	require.Equal(t, int64(13), *detail.OutputTokens)
	require.Equal(t, "1.25", *detail.RateMultiplier)
	require.Equal(t, int16(2), *detail.BillingType)
	require.Equal(t, "1.50000000", *detail.BalanceCost)
	require.Equal(t, "1.00000000", *detail.SubscriptionCost)
	require.Equal(t, "0.12500000", *detail.AccountStatsCost)
	require.Equal(t, int64(2), *detail.UsageLogID)
	require.WithinDuration(t, now, *detail.RequestCreatedAt, time.Second)
	require.Equal(t, "usage_log_available", detail.EvidenceStatus)
}
