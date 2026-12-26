package repository

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func requireHoldBlocked(t *testing.T, row service.BalanceHoldReview) {
	t.Helper()
	require.False(t, row.Reviewable)
	require.Empty(t, row.ReviewSnapshot)
	require.Empty(t, row.WaiverSnapshot)
	require.Empty(t, row.ExceptionSnapshot)
}

func TestHoldRecoverySystemIdentityPostgres(t *testing.T) {
	const posting = `INSERT INTO usage_billing_dedup_archive(api_key_id,request_id,request_fingerprint,created_at,observation_user_id,balance_cost) VALUES(778,'client:trace-only','fp',now(),43,0.08)`
	for _, tc := range []struct {
		name, setup, reason string
		bound               bool
	}{
		{"legacy_archive", posting, "billing_evidence", false},
		{"bound_archive", posting, "billing_evidence", true},
		{"other_key_same_wallet", `INSERT INTO usage_billing_dedup(api_key_id,request_id,request_fingerprint,observation_user_id) VALUES(779,'client:trace-only','fp',43)`, "billing_evidence", true},
		{"job_by_request", `INSERT INTO billing_usage_settlement_jobs(user_id,reservation_id,api_key_id,request_id,fingerprint,payload) VALUES(43,gen_random_uuid(),778,'client:trace-only','f','{}')`, "billing_evidence", false},
		{"two_clients", `INSERT INTO ops_system_logs VALUES('unknown',43,'other',778)`, "ambiguous_request", false},
		{"two_keys", `INSERT INTO ops_system_logs VALUES('unknown',43,'trace-only',777)`, "ambiguous_request", false},
		{"cross_gateway", `INSERT INTO ops_error_logs(user_id,request_id,client_request_id) VALUES(43,'different','trace-only')`, "ambiguous_request", true},
		{"partial_system_identity", `UPDATE ops_system_logs SET api_key_id=NULL WHERE request_id='unknown'`, "incomplete_history", false},
		{"split_system_identity", `UPDATE ops_system_logs SET api_key_id=NULL WHERE request_id='unknown';INSERT INTO ops_system_logs VALUES('unknown',43,NULL,778)`, "incomplete_history", false},
		{"proof_only_sibling", `SELECT modurelay_record_hold_proofs(43,ARRAY[reservation_id],'never_sent',jsonb_build_object(reservation_id::text,jsonb_build_object('client_request_id','trace-only'))) FROM billing_balance_reservations WHERE gateway_request_id='third'`, "ambiguous_request", true},
		{"no_conflict", `INSERT INTO ops_system_logs VALUES('unknown',42,'other',779)`, "released", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, db := batchFixture(t)
			ctx := t.Context()
			_, err := db.Exec(`INSERT INTO ops_system_logs VALUES('unknown',43,'trace-only',778);` + tc.setup)
			require.NoError(t, err)
			page, err := r.BalanceHoldDetails(ctx, 43, 0)
			require.NoError(t, err)
			row := page.Items[1]
			require.Equal(t, "unknown", row.GatewayRequestID)
			if tc.setup == posting {
				require.Equal(t, "balance_charged", row.Diagnosis.Reason)
			}
			if tc.reason != "released" {
				requireHoldBlocked(t, row)
			}
			if tc.bound {
				err = r.saveReleaseProof(ctx, 43, []string{row.ReservationID}, "never_sent", service.HoldProofKeys{APIKeyID: 778, ClientID: "trace-only"})
			} else {
				_, err = db.Exec(`SELECT modurelay_record_hold_proofs(43,ARRAY[$1::uuid],'never_sent')`, row.ReservationID)
			}
			require.NoError(t, err)
			require.NoError(t, r.RecoverBalanceHolds(ctx))
			var reason string
			var held bool
			require.NoError(t, db.QueryRow(`SELECT coalesce(p.conflict_reason,p.outcome,'pending'),h.reservation_id IS NOT NULL FROM billing_balance_release_proofs p LEFT JOIN billing_balance_reservations h USING(user_id,reservation_id) WHERE p.reservation_id=$1`, row.ReservationID).Scan(&reason, &held))
			require.Equal(t, tc.reason, reason)
			require.Equal(t, tc.reason != "released", held)
			if held {
				summary, err := r.GetBalanceReservationSummary(ctx, 43)
				require.NoError(t, err)
				require.Equal(t, "0.40000000", summary.Reserved)
				require.Equal(t, "1.00000000", summary.Balance)
			}
		})
	}
}

func TestHoldCrossGatewayRetentionPostgres(t *testing.T) {
	// Unlike a temporary change in usage fields, a retired conflicting trace
	// must permanently invalidate a previously issued zero-usage snapshot.
	t.Run("historical_zero", func(t *testing.T) {
		r, db := historicalZeroFixture(t)
		ctx := t.Context()
		page, err := r.BalanceHoldDetails(ctx, 42, 0)
		require.NoError(t, err)
		require.Equal(t, "zero_usage", page.Items[0].ExceptionKind)
		stale := exceptionRequest(page.Items[0])
		for _, stmt := range []string{
			`INSERT INTO ops_system_logs(user_id,request_id,client_request_id,api_key_id) VALUES(42,'different','c1',777)`,
			`DELETE FROM ops_system_logs`,
		} {
			_, err = db.Exec(stmt)
			require.NoError(t, err)
			page, err = r.BalanceHoldDetails(ctx, 42, 0)
			require.NoError(t, err)
			requireHoldBlocked(t, page.Items[0])
			_, err = r.WaiveBalanceHolds(ctx, 7, 42, stale)
			require.Error(t, err)
			assertProtectedBalanceState(t, db, "1", "0.50000001", 2, 1)
		}
	})
	for _, tc := range []struct{ name, setup, cleanup string }{
		{"origin_system", `UPDATE billing_balance_reservations SET hold_origin='{"client":"shared","key":778}' WHERE gateway_request_id='unknown'`, `DELETE FROM ops_system_logs`},
		{"origin_error", `UPDATE billing_balance_reservations SET hold_origin='{"client":"shared","key":778}' WHERE gateway_request_id='unknown'`, `TRUNCATE ops_error_logs`},
		{"system_error", `INSERT INTO ops_system_logs VALUES('unknown',43,'shared',778)`, `DELETE FROM ops_error_logs WHERE request_id='closed'`},
		{"error_system", `INSERT INTO ops_error_logs(user_id,api_key_id,request_id,client_request_id,request_path,status_code,error_phase) VALUES(43,778,'unknown','shared','/v1/messages',400,'request')`, `TRUNCATE ops_system_logs`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, db := batchFixture(t)
			ctx := t.Context()
			_, err := db.Exec(`UPDATE billing_balance_reservations SET created_at=now()-interval '4 days' WHERE user_id=43;` + tc.setup)
			require.NoError(t, err)
			read := func() service.BalanceHoldReview {
				t.Helper()
				p, err := r.BalanceHoldDetails(ctx, 43, 0)
				require.NoError(t, err)
				require.Equal(t, "unknown", p.Items[1].GatewayRequestID)
				return p.Items[1]
			}
			before := read()
			if tc.name == "error_system" {
				require.True(t, before.Reviewable)
			} else {
				require.NotEmpty(t, before.ExceptionSnapshot)
			}
			if tc.name == "origin_error" || tc.name == "system_error" {
				_, err = db.Exec(`INSERT INTO ops_error_logs(user_id,api_key_id,request_id,client_request_id) VALUES(43,778,'closed','shared')`)
			} else {
				_, err = db.Exec(`INSERT INTO ops_system_logs VALUES('closed',43,'shared',778),('closed',42,'shared',777)`)
			}
			require.NoError(t, err)
			require.Equal(t, "correlation_conflict", read().Diagnosis.Reason)
			_, err = db.Exec(tc.cleanup)
			require.NoError(t, err)
			after := read()
			requireHoldBlocked(t, after)
			require.Equal(t, "retained_evidence", after.Diagnosis.Reason)
			if before.ExceptionSnapshot != "" {
				_, err = r.WaiveBalanceHolds(ctx, 7, 43, exceptionRequest(before))
				require.Error(t, err, "retiring the conflicting request must not restore an old snapshot")
			}
		})
	}
}

func TestHoldTerminalConsistencyPostgres(t *testing.T) {
	for _, tc := range []struct {
		name          string
		wire, attempt int
		id            string
		allowed       bool
	}{
		{"success_vs_error", 200, 200, "try-1", false},
		{"attempt_success", 502, 200, "try-1", false},
		{"wire_success", 200, 503, "try-1", false},
		{"failure_status_changed", 502, 502, "try-1", false},
		{"missing_id", 502, 503, "", false},
		{"consistent", 502, 503, "try-1", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, db := batchFixture(t)
			ctx := t.Context()
			stale := walletWaiver(t, r, 42)
			_, err := db.Exec(`UPDATE billing_balance_reservations SET hold_origin=jsonb_build_object('key',777,'route','/v1/messages','client','c1','terminal',jsonb_build_object('at',now()-interval '22 hours','status',$1::int,'attempts',jsonb_build_array(
                jsonb_build_object('account_id',55,'upstream_request_id',$2::text,'upstream_status_code',$3::int),
                jsonb_build_object('account_id',56,'upstream_request_id','try-2','upstream_status_code',503)))) WHERE gateway_request_id='first'`, tc.wire, tc.id, tc.attempt)
			require.NoError(t, err)
			page, err := r.BalanceHoldDetails(ctx, 42, 0)
			require.NoError(t, err)
			row := page.Items[0]
			if tc.allowed {
				require.True(t, row.Reviewable)
				return
			}
			requireHoldBlocked(t, row)
			require.Equal(t, "attempt_conflict", row.Diagnosis.Reason)
			_, err = r.WaiveBalanceHolds(ctx, 7, 42, stale)
			require.Error(t, err)
			assertProtectedBalanceState(t, db, "1", "0.50000001", 2, 0)
		})
	}
}

func TestHoldWireSuccessWithoutOpsPostgres(t *testing.T) {
	for _, tc := range []struct {
		name     string
		attempts []*service.OpsUpstreamErrorEvent
	}{
		{"no_attempt", nil},
		{"missing_id", []*service.OpsUpstreamErrorEvent{{AccountID: 55, UpstreamStatusCode: 502}}},
		{"failed_retry_only", []*service.OpsUpstreamErrorEvent{{AccountID: 55, UpstreamRequestID: "prior", UpstreamStatusCode: 502}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := recoveryFixture(t)
			svc := newProtectedBalanceService(t, db, nil)
			ctx := context.WithValue(t.Context(), ctxkey.RequestID, "gateway")
			ctx = context.WithValue(ctx, ctxkey.ClientRequestID, "client-case")
			ctx = service.WithHoldOrigin(service.WithHoldAPIKey(ctx, 777), "sample", "/v1/responses")
			hold, err := svc.ReserveInflight(ctx, &service.User{ID: 42}, nil, nil, .2)
			require.NoError(t, err)
			service.MarkInflightBalanceDispatched(service.WithInflightReservation(ctx, hold))
			hold.ObserveHTTPReturn(200, tc.attempts)
			hold.HandlerDone()
			_, err = db.Exec(`UPDATE billing_balance_reservations SET created_at=now()-interval '3 days',hold_origin=jsonb_set(hold_origin,'{terminal,at}',to_jsonb(now()-interval '2 days'))`)
			require.NoError(t, err)
			r := &userRepository{sql: db}
			page, err := r.BalanceHoldDetails(ctx, 42, 0)
			require.NoError(t, err)
			row := page.Items[0]
			require.Equal(t, 200, row.Diagnosis.WireStatus)
			requireHoldBlocked(t, row)
			require.Equal(t, "handoff_unknown", row.Diagnosis.Barrier)
		})
	}
}

func TestHoldArchiveLockBudgetPostgres(t *testing.T) {
	const total = 10000
	for _, single := range []bool{false, true} {
		name := "distinct_wallets"
		if single {
			name = "same_wallet"
		}
		t.Run(name, func(t *testing.T) {
			db := recoveryFixture(t)
			for i := 0; i < total; i += 500 {
				_, err := db.Exec(`INSERT INTO usage_billing_dedup(api_key_id,request_id,request_fingerprint,created_at,observation_user_id,balance_cost)
                    SELECT CASE WHEN $3 THEN 778 ELSE n END,'local:'||n,'fp',now()-interval '100 days',CASE WHEN $3 THEN 43 ELSE n END,0.01 FROM generate_series($1::bigint,$2::bigint) n`, i+1, i+500, single)
				require.NoError(t, err)
			}
			repo := &dashboardAggregationRepository{sql: db}
			require.NoError(t, repo.CleanupUsageBillingDedup(t.Context(), time.Now().Add(-24*time.Hour)))
			var live, archive, batches int
			require.NoError(t, db.QueryRow(`SELECT (SELECT count(*) FROM usage_billing_dedup),count(*),count(DISTINCT xmin::text) FROM usage_billing_dedup_archive WHERE balance_cost=0.01`).Scan(&live, &archive, &batches))
			require.Zero(t, live)
			require.Equal(t, total, archive)
			require.Greater(t, batches, 1, "the lock budget must reset between archive batches")
		})
	}
}

// An existing cold key is not confirmation that this live posting was copied.
// Keep both pieces of evidence and make progress even past a full conflicting batch.
func TestHoldArchiveConflictPostgres(t *testing.T) {
	db := recoveryFixture(t)
	_, err := db.Exec(`INSERT INTO usage_billing_dedup(api_key_id,request_id,request_fingerprint,created_at,observation_user_id,balance_cost)
        SELECT 778,'local:'||n,'live',now()-interval '100 days',43,0.08 FROM generate_series(1,$1::int+1) n`, usageBillingDedupCleanupBatchSize)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO usage_billing_dedup_archive(api_key_id,request_id,request_fingerprint,created_at,observation_user_id,balance_cost)
        SELECT 778,'local:'||n,'cold',now()-interval '101 days',43,0.04 FROM generate_series(1,$1::int) n`, usageBillingDedupCleanupBatchSize)
	require.NoError(t, err)
	repo := &dashboardAggregationRepository{sql: db}
	for range 2 {
		err = repo.CleanupUsageBillingDedup(t.Context(), time.Now().Add(-24*time.Hour))
		require.ErrorContains(t, err, "archive conflict")
		var live, cold, copied int
		require.NoError(t, db.QueryRow(`SELECT (SELECT count(*) FROM usage_billing_dedup WHERE request_fingerprint='live' AND balance_cost=0.08),
            count(*) FILTER (WHERE request_fingerprint='cold' AND balance_cost=0.04),
            count(*) FILTER (WHERE request_fingerprint='live' AND balance_cost=0.08 AND settlement_id IS NOT NULL) FROM usage_billing_dedup_archive`).Scan(&live, &cold, &copied))
		require.Equal(t, usageBillingDedupCleanupBatchSize, live)
		require.Equal(t, live, cold)
		require.Equal(t, 1, copied)
	}
}
