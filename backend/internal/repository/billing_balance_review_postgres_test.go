package repository

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestReviewedBalanceReleasePostgres(t *testing.T) {
	db := recoveryFixture(t)
	_, err := db.Exec(`INSERT INTO billing_balance_reservation_totals VALUES(42,0.5);
        INSERT INTO billing_balance_reservations (user_id,reservation_id,gateway_request_id,amount_usd,created_at) VALUES
        (42,'10000000-0000-4000-8000-000000000001','gw1',0.3,now()-interval '1 day'),(42,'10000000-0000-4000-8000-000000000002','gw2',0.2,now()-interval '1 day');
        INSERT INTO ops_error_logs(user_id,api_key_id,request_id,client_request_id,request_path,status_code,upstream_status_code,error_phase,upstream_errors) VALUES
        (42,777,'gw1','one','/v1/messages',502,503,'upstream','[{"account_id":123,"upstream_request_id":"up1","upstream_status_code":503}]'),
        (42,777,'gw2','two','/v1/messages',400,NULL,'request',NULL);`)
	require.NoError(t, err)
	ctx := context.Background()
	before := time.Now().UTC().Add(-2 * time.Hour)
	proof := BalanceHoldProof{UserID: 42, ReservationID: uuid.MustParse("10000000-0000-4000-8000-000000000001"), GatewayRequestID: "gw1", AmountUSD: "0.30000000", ErrorID: 1, Kind: "provider_confirmed_unbilled", Reference: "case_42_approval_1", Reviewer: "finance", Before: before}
	checkWallet := func(want string, audits int) {
		var actual, total, details string
		var count int
		require.NoError(t, db.QueryRow(`SELECT balance::text,reserved_usd::text,(SELECT sum(amount_usd)::text FROM billing_balance_reservations WHERE user_id=42),(SELECT count(*) FROM billing_balance_review_audit) FROM users JOIN billing_balance_reservation_totals ON user_id=id WHERE id=42`).Scan(&actual, &total, &details, &count))
		require.Equal(t, "1.00000000", actual)
		require.Equal(t, want, total)
		require.Equal(t, total, details)
		require.Equal(t, audits, count)
	}
	report, err := InspectBalanceHolds(ctx, db, 42, before)
	require.NoError(t, err)
	require.Len(t, report, 2)
	require.Equal(t, "upstream_review", report[0].Disposition)
	proof.Snapshot = report[0].ReviewSnapshot
	require.Len(t, proof.Snapshot, 64)
	require.Equal(t, "local_review", report[1].Disposition)
	repo := &userRepository{sql: db}
	alerts, err := repo.BalanceHoldAlerts(ctx, service.HoldAlertQuery{})
	require.NoError(t, err)
	require.Len(t, alerts, 1)
	require.Equal(t, "0.50000000", alerts[0].Amount)
	details, err := repo.BalanceHoldDetails(ctx, 42, 0)
	require.NoError(t, err)
	require.Len(t, details.Items, 2)
	require.True(t, details.Items[1].Reviewable)
	checkWallet("0.50000000", 0)
	summary, err := (&userRepository{sql: db}).GetBalanceReservationSummary(ctx, 42)
	require.NoError(t, err)
	require.Equal(t, "0.50000000", summary.Available)
	require.Equal(t, "0.50000000", summary.Reserved)
	require.EqualValues(t, 2, summary.OlderThan2h)
	require.EqualValues(t, 2, summary.Count)
	for _, mutate := range []func(*BalanceHoldProof){
		func(p *BalanceHoldProof) { p.AmountUSD = "0.30000001" },
		func(p *BalanceHoldProof) { p.UserID = 43 },
		func(p *BalanceHoldProof) { p.Reference = "" },
		func(p *BalanceHoldProof) { p.Snapshot = "" },
		func(p *BalanceHoldProof) { p.Snapshot = report[1].ReviewSnapshot },
		func(p *BalanceHoldProof) { p.Kind = "confirmed_not_sent" },
		func(p *BalanceHoldProof) { p.GatewayRequestID = "other" },
		func(p *BalanceHoldProof) { p.ErrorID = 2 },
		func(p *BalanceHoldProof) { p.Before = time.Now().Add(-48 * time.Hour) },
	} {
		bad := proof
		mutate(&bad)
		require.Error(t, ReleaseReviewedBalanceHold(ctx, db, bad))
		checkWallet("0.50000000", 0)
	}
	for _, tc := range []struct{ setup, cleanup string }{
		{`UPDATE billing_balance_reservations SET created_at=now() WHERE gateway_request_id='gw2'`, `UPDATE billing_balance_reservations SET created_at=now()-interval '1 day' WHERE gateway_request_id='gw2'`},
		{`UPDATE ops_error_logs SET upstream_errors=jsonb_set(upstream_errors,'{0,upstream_request_id}','"changed"') WHERE id=1`, `UPDATE ops_error_logs SET upstream_errors=jsonb_set(upstream_errors,'{0,upstream_request_id}','"up1"') WHERE id=1`},
		{`UPDATE ops_error_logs SET client_request_id='new-id' WHERE id=1`, `UPDATE ops_error_logs SET client_request_id='one' WHERE id=1`},
		{`INSERT INTO usage_logs(request_id,upstream_request_id,api_key_id,actual_cost) VALUES ('unrelated','up1',777,0)`, `DELETE FROM usage_logs`},
		{`UPDATE users SET ops_ledger_coverage_gap=true WHERE id=42`, `UPDATE users SET ops_ledger_coverage_gap=false WHERE id=42`},
		{`UPDATE users SET ops_balance_expected=2 WHERE id=42`, `UPDATE users SET ops_balance_expected=1 WHERE id=42`},
		{`INSERT INTO ops_billing_intents(user_id,request_id,api_key_id,request_fingerprint,operation,payload) VALUES (42,'client:one',777,'abc','usage','{}')`, `DELETE FROM ops_billing_intents`},
		{`UPDATE billing_balance_reservation_totals SET reserved_usd=0.51`, `UPDATE billing_balance_reservation_totals SET reserved_usd=0.5`},
		{`UPDATE billing_balance_reservations SET deferred_api_key_id=777,deferred_request_id='video' WHERE gateway_request_id='gw1'`, `UPDATE billing_balance_reservations SET deferred_api_key_id=NULL,deferred_request_id=NULL`},
		{`INSERT INTO billing_usage_settlement_jobs(user_id,reservation_id,request_id,api_key_id,fingerprint,payload) SELECT user_id,reservation_id,'client:one',777,'abc','{}' FROM billing_balance_reservations WHERE gateway_request_id='gw1'`, `DELETE FROM billing_usage_settlement_jobs`},
		{`INSERT INTO usage_logs(request_id,api_key_id,actual_cost) VALUES ('client:one',777,0)`, `DELETE FROM usage_logs`},
		{`INSERT INTO usage_billing_dedup(request_id,api_key_id,request_fingerprint) VALUES ('local:gw1',777,'abc')`, `DELETE FROM usage_billing_dedup`},
		{`INSERT INTO usage_billing_dedup_archive(request_id,api_key_id,request_fingerprint) VALUES ('client:one',777,'abc')`, `DELETE FROM usage_billing_dedup_archive`},
		{`UPDATE ops_error_logs SET upstream_errors='[{"dropped_earlier_attempts":1}]' WHERE id=1`, `UPDATE ops_error_logs SET upstream_errors='[{"account_id":123,"upstream_request_id":"up1","upstream_status_code":503}]' WHERE id=1`},
		{`UPDATE billing_balance_reservations SET gateway_request_id='gw1' WHERE gateway_request_id='gw2'`, `UPDATE billing_balance_reservations SET gateway_request_id='gw2' WHERE amount_usd=0.2`},
	} {
		_, err = db.Exec(tc.setup)
		require.NoError(t, err)
		require.Error(t, ReleaseReviewedBalanceHold(ctx, db, proof), tc.setup)
		_, err = db.Exec(tc.cleanup)
		require.NoError(t, err)
		checkWallet("0.50000000", 0)
	}
	other, err := db.Begin()
	require.NoError(t, err)
	defer func() { _ = other.Rollback() }()
	_, err = other.Exec(`SELECT pg_advisory_xact_lock(`+billingBalanceHoldLock+`)`, 42)
	require.NoError(t, err)
	require.ErrorContains(t, ReleaseReviewedBalanceHold(ctx, db, proof), "wallet is busy")
	require.NoError(t, other.Rollback())
	checkWallet("0.50000000", 0)
	// A post-audit failure rolls back the receipt AND both wallet projections.
	_, err = db.Exec(`ALTER TABLE billing_balance_reservation_totals ADD CONSTRAINT injected_failure CHECK (reserved_usd>=0.5)`)
	require.NoError(t, err)
	require.Error(t, ReleaseReviewedBalanceHold(ctx, db, proof))
	checkWallet("0.50000000", 0)
	_, err = db.Exec(`ALTER TABLE billing_balance_reservation_totals DROP CONSTRAINT injected_failure`)
	require.NoError(t, err)
	require.NoError(t, ReleaseReviewedBalanceHold(ctx, db, proof))
	checkWallet("0.20000000", 1)
	require.Error(t, ReleaseReviewedBalanceHold(ctx, db, proof))
	checkWallet("0.20000000", 1)
	var ref string
	require.NoError(t, db.QueryRow(`SELECT evidence_ref FROM billing_balance_review_audit WHERE user_id=42 AND reservation_id=$1`, proof.ReservationID).Scan(&ref))
	require.Equal(t, proof.Reference, ref)
	proof.ReservationID = uuid.MustParse("10000000-0000-4000-8000-000000000002")
	proof.GatewayRequestID = "gw2"
	proof.AmountUSD = "0.20000000"
	proof.Kind = "confirmed_not_sent"
	proof.ErrorID = 2
	report, err = InspectBalanceHolds(ctx, db, 42, before)
	require.NoError(t, err)
	require.Len(t, report, 1)
	proof.Snapshot = report[0].ReviewSnapshot
	require.Error(t, ReleaseReviewedBalanceHold(ctx, db, proof), "evidence must not be reused")
	checkWallet("0.20000000", 1)
	proof.Reference = "case_42_approval_2"
	approval := service.BalanceHoldApproval{Snapshot: proof.Snapshot, ErrorID: proof.ErrorID, GatewayRequestID: proof.GatewayRequestID, AmountUSD: proof.AmountUSD, Kind: proof.Kind, Reference: proof.Reference}
	require.Error(t, repo.ApproveBalanceHold(ctx, 42, proof.ReservationID, 7, approval))
	approval.ConfirmDrained = true
	require.Error(t, repo.ApproveBalanceHold(ctx, 42, proof.ReservationID, 0, approval))
	wrongAmount := approval
	wrongAmount.AmountUSD = "0.20000001"
	require.Error(t, repo.ApproveBalanceHold(ctx, 42, proof.ReservationID, 42, wrongAmount))
	checkWallet("0.20000000", 1)
	require.NoError(t, repo.ApproveBalanceHold(ctx, 42, proof.ReservationID, 42, approval))
	var actor string
	require.NoError(t, db.QueryRow(`SELECT reviewer FROM billing_balance_review_audit WHERE user_id=42 AND reservation_id=$1`, proof.ReservationID).Scan(&actor))
	require.Equal(t, "admin:42", actor)
	require.Error(t, repo.ApproveBalanceHold(ctx, 42, proof.ReservationID, 7, approval))
	summary, err = (&userRepository{sql: db}).GetBalanceReservationSummary(ctx, 42)
	require.NoError(t, err)
	require.Equal(t, "1.00000000", summary.Balance)
	require.Equal(t, summary.Balance, summary.Available)
	require.Zero(t, summary.Count)
}
