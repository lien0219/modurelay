package repository

import (
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestHoldUsageRetentionPostgres(t *testing.T) {
	for _, tc := range []struct {
		name            string
		archived, proof bool
	}{
		{"manual_usage_only", false, false},
		{"automatic_usage_only", false, true},
		{"manual_archive_control", true, false},
		{"automatic_archive_control", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, db := batchFixture(t)
			ctx := t.Context()
			_, err := db.Exec(`UPDATE billing_balance_reservations SET created_at=now()-interval '150 days',hold_origin='{"key":778,"client":"aging","route":"/v1/responses"}' WHERE gateway_request_id='unknown'`)
			require.NoError(t, err)
			read := func() service.BalanceHoldReview {
				t.Helper()
				v, e := r.BalanceHoldDetails(ctx, 43, 0)
				require.NoError(t, e)
				require.Len(t, v.Items, 2)
				require.Equal(t, "unknown", v.Items[1].GatewayRequestID)
				return v.Items[1]
			}
			orig := read()
			require.Equal(t, "orphan", orig.ExceptionKind)
			_, err = db.Exec(`INSERT INTO usage_logs(user_id,api_key_id,request_id,actual_cost,total_cost,created_at) VALUES(43,778,'client:aging',0.08,0.08,now()-interval '120 days')`)
			require.NoError(t, err)
			if tc.archived {
				_, err = db.Exec(`INSERT INTO usage_billing_dedup_archive(request_id,api_key_id,request_fingerprint,created_at,balance_cost,observation_user_id) VALUES('client:aging',778,'fp',now()-interval '120 days',0.08,43)`)
				require.NoError(t, err)
			}
			before := read()
			requireHoldBlocked(t, before)
			_, err = r.WaiveBalanceHolds(ctx, 7, 43, exceptionRequest(orig))
			require.Error(t, err)
			if tc.proof {
				require.NoError(t, r.saveReleaseProof(ctx, 43, []string{orig.ReservationID}, "never_sent", service.HoldProofKeys{APIKeyID: 778, ClientID: "aging"}))
			}
			agg := &dashboardAggregationRepository{sql: db}
			require.NoError(t, agg.cleanupUsageLogsBatches(ctx, time.Now().AddDate(0, 0, -90)))
			if tc.proof {
				require.NoError(t, r.RecoverBalanceHolds(ctx))
				var kept bool
				var decision string
				require.NoError(t, db.QueryRow(`SELECT EXISTS(SELECT 1 FROM billing_balance_reservations h WHERE h.reservation_id=p.reservation_id),coalesce(conflict_reason,outcome,'pending') FROM billing_balance_release_proofs p WHERE reservation_id=$1`, orig.ReservationID).Scan(&kept, &decision))
				t.Logf("usage veto before=%s recovery=%s reservation_retained=%t", before.Diagnosis.Reason, decision, kept)
				require.True(t, kept)
				require.Equal(t, "incomplete_history", decision)
			} else {
				after := read()
				t.Logf("before=%s after=%s exception=%s snapshot_restored=%t", before.Diagnosis.Reason, after.Diagnosis.Reason, after.ExceptionKind, after.ExceptionSnapshot == orig.ExceptionSnapshot)
				stale := exceptionRequest(orig)
				_, err = r.WaiveBalanceHolds(ctx, 7, 43, stale)
				require.Error(t, err, "retention must not restore an old waiver snapshot")
				s, summaryErr := r.GetBalanceReservationSummary(ctx, 43)
				require.NoError(t, summaryErr)
				require.Equal(t, "1.00000000", s.Balance)
				require.Equal(t, "0.40000000", s.Reserved)
				require.Equal(t, "retained_evidence", after.Diagnosis.Reason)
				requireHoldBlocked(t, after)
			}
		})
	}
}

func TestHoldOpsCleanupLocksPostgres(t *testing.T) {
	for _, name := range []string{"admin_20000_wallets", "truncate_20000_wallets", "admin_same_wallet"} {
		t.Run(name, func(t *testing.T) {
			db := recoveryFixture(t)
			ctx := t.Context()
			_, err := db.Exec(`ALTER TABLE ops_system_logs ADD COLUMN created_at timestamptz NOT NULL DEFAULT now()-interval '40 days'; CREATE INDEX fixture_logs_client ON ops_system_logs(client_request_id); CREATE INDEX fixture_hold_gateway ON billing_balance_reservations(user_id,gateway_request_id)`)
			require.NoError(t, err)
			const count = 20000
			if name == "admin_same_wallet" {
				_, err = db.Exec(`INSERT INTO billing_balance_reservation_totals VALUES(100,200)`)
			} else {
				_, err = db.Exec(`INSERT INTO billing_balance_reservation_totals(user_id,reserved_usd) SELECT n,0.01 FROM generate_series(100,20099) n`)
			}
			require.NoError(t, err)
			for i := 0; i < count; i += 500 {
				_, err = db.Exec(`INSERT INTO billing_balance_reservations(user_id,reservation_id,gateway_request_id,amount_usd,created_at) SELECT CASE WHEN $3 THEN 100 ELSE n END,gen_random_uuid(),'gw-'||n,0.01,now()-interval '45 days' FROM generate_series($1::bigint,$2::bigint) n`, i+100, i+599, name == "admin_same_wallet")
				require.NoError(t, err)
				_, err = db.Exec(`INSERT INTO ops_system_logs(request_id,user_id,client_request_id,api_key_id) SELECT 'gw-'||n,CASE WHEN $3 THEN 100 ELSE n END,'cid-'||n,778 FROM generate_series($1::bigint,$2::bigint) n`, i+100, i+599, name == "admin_same_wallet")
				require.NoError(t, err)
			}
			_, err = db.Exec(`ANALYZE ops_system_logs; ANALYZE billing_balance_reservations`)
			require.NoError(t, err)
			var maxConn, maxLocks, live, retained int
			require.NoError(t, db.QueryRow(`SELECT current_setting('max_connections')::int,current_setting('max_locks_per_transaction')::int`).Scan(&maxConn, &maxLocks))
			if name == "truncate_20000_wallets" {
				_, err = db.ExecContext(ctx, `TRUNCATE ops_system_logs`)
			} else {
				cutoff := time.Now().AddDate(0, 0, -30)
				var n int64
				n, err = (&opsRepository{db: db}).DeleteSystemLogs(ctx, &service.OpsSystemLogCleanupFilter{EndTime: &cutoff})
				if err == nil {
					require.EqualValues(t, count, n)
				}
			}
			require.NoError(t, db.QueryRow(`SELECT (SELECT count(*) FROM ops_system_logs),(SELECT count(*) FROM billing_hold_retained_evidence)`).Scan(&live, &retained))
			t.Logf("max_connections=%d max_locks_per_transaction=%d logs_remaining=%d markers=%d error=%v", maxConn, maxLocks, live, retained, err)
			require.NoError(t, err)
			require.Zero(t, live)
			require.Equal(t, count, retained)
			if name != "truncate_20000_wallets" {
				var commits int
				require.NoError(t, db.QueryRow(`SELECT count(DISTINCT xmin::text) FROM billing_hold_retained_evidence`).Scan(&commits))
				require.Greater(t, commits, 1)
			}
		})
	}
}

func TestHoldUsageRetentionFullSchemaPostgres(t *testing.T) {
	for _, mode := range []string{"no_cleanup", "retention", "cleanup_task"} {
		t.Run(mode, func(t *testing.T) {
			db := newMonitoringMigrationDB(t)
			ctx := t.Context()
			require.NoError(t, ApplyMigrations(ctx, db))
			r := &userRepository{sql: db}
			_, err := db.ExecContext(ctx, `INSERT INTO users (id,email,password_hash,balance) VALUES (42,'fixture@example.test','fixture',1);
 INSERT INTO accounts (id,name,platform,type) VALUES (60,'fixture','openai','apikey');
 INSERT INTO api_keys (id,user_id,key,name) VALUES (15,42,'fixture-only','fixture');
 INSERT INTO billing_balance_reservation_totals(user_id,reserved_usd) VALUES(42,0.3);
 INSERT INTO billing_balance_reservations(user_id,reservation_id,amount_usd,gateway_request_id,created_at,hold_origin)
 VALUES(42,gen_random_uuid(),0.2,'manual',now()-interval '150 days','{"key":15,"client":"manual-case","route":"/v1/responses"}'),
 (42,gen_random_uuid(),0.1,'automatic',now()-interval '150 days','{"key":15,"client":"auto-case","route":"/v1/responses"}');
 INSERT INTO usage_logs(user_id,api_key_id,account_id,model,request_id,input_tokens,actual_cost,total_cost,created_at) VALUES
 (42,15,60,'sample','client:manual-case',200,0.08,0.08,now()-interval '120 days'),
 (42,15,60,'sample','client:auto-case',100,0.04,0.04,now()-interval '120 days');`)
			require.NoError(t, err)
			page, err := r.BalanceHoldDetails(ctx, 42, 0)
			require.NoError(t, err)
			require.Len(t, page.Items, 2)
			for _, v := range page.Items {
				requireHoldBlocked(t, v)
				require.Equal(t, "usage_without_charge", v.Diagnosis.Reason)
			}
			require.NoError(t, r.saveReleaseProof(ctx, 42, []string{page.Items[1].ReservationID}, "never_sent", service.HoldProofKeys{APIKeyID: 15, ClientID: "auto-case"}))
			agg := newDashboardAggregationRepositoryWithSQL(db)
			switch mode {
			case "retention":
				require.NoError(t, agg.CleanupUsageLogs(ctx, time.Now().AddDate(0, 0, -90)))
			case "cleanup_task":
				n, err := (&usageCleanupRepository{sql: db}).DeleteUsageLogsBatch(ctx, service.UsageCleanupFilters{StartTime: time.Now().AddDate(0, 0, -140), EndTime: time.Now().AddDate(0, 0, -90)}, 500)
				require.NoError(t, err)
				require.EqualValues(t, 2, n)
			}
			page, err = r.BalanceHoldDetails(ctx, 42, 0)
			require.NoError(t, err)
			require.Len(t, page.Items, 2)
			v := page.Items[0]
			requireHoldBlocked(t, v)
			if mode != "no_cleanup" {
				require.Equal(t, "retained_evidence", v.Diagnosis.Reason)
				sample, _, err := r.SampleHoldPatrol(ctx)
				require.NoError(t, err)
				require.EqualValues(t, 2, sample.RetainedUsage)
				var signals int
				require.NoError(t, db.QueryRow(`SELECT count(*) FROM billing_hold_retained_evidence WHERE source='usage_logs' AND usage_activity_seen AND usage_cost_seen`).Scan(&signals))
				require.Equal(t, 2, signals)
			}
			require.NoError(t, r.RecoverBalanceHolds(ctx))
			var decision string
			require.NoError(t, db.QueryRow(`SELECT coalesce(conflict_reason,outcome,'pending') FROM billing_balance_release_proofs WHERE user_id=42`).Scan(&decision))
			s, err := r.GetBalanceReservationSummary(ctx, 42)
			require.NoError(t, err)
			require.Contains(t, []string{"incomplete_history", "billing_evidence"}, decision)
			require.Equal(t, "1.00000000", s.Balance)
			require.Equal(t, "0.30000000", s.Reserved)
		})
	}
}

// These mutations used to be undone by deleting the log in a shared fixture.
// Retirement now permanently vetoes the original single and batch reviews.
func TestHoldRetiredUsageReviewPostgres(t *testing.T) {
	for _, tc := range []struct{ name, req, upstream string }{
		{"client", "client:c1", ""}, {"upstream", "different", "try-1"}, {"gateway", "first", ""}, {"local", "local:first", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			r, db := batchFixture(t)
			req := batchSelection(t, r)
			b, err := r.PrepareHoldBatch(ctx, 7, req)
			require.NoError(t, err)
			w := walletWaiver(t, r, 42)
			p, err := r.BalanceHoldDetails(ctx, 42, 0)
			require.NoError(t, err)
			row := p.Items[0]
			proof := BalanceHoldProof{UserID: 42, ReservationID: uuid.MustParse(row.ReservationID), GatewayRequestID: row.GatewayRequestID, AmountUSD: row.AmountUSD, ErrorID: row.ErrorID, Snapshot: row.ReviewSnapshot, Kind: "provider_confirmed_unbilled", Reference: "case-42", Reviewer: "finance", Before: time.Now().Add(-2 * time.Hour)}
			var id int64
			require.NoError(t, db.QueryRow(`INSERT INTO usage_logs(request_id,upstream_request_id,api_key_id,actual_cost) VALUES($1,$2,777,0) RETURNING id`, tc.req, tc.upstream).Scan(&id))
			for _, retired := range []bool{false, true} {
				if retired {
					require.NoError(t, (&usageLogRepository{sql: db}).Delete(ctx, id))
				}
				p, err = r.BalanceHoldDetails(ctx, 42, 0)
				require.NoError(t, err)
				requireHoldBlocked(t, p.Items[0])
				require.True(t, p.Items[1].Reviewable)
				require.Error(t, ReleaseReviewedBalanceHold(ctx, db, proof))
				_, err = r.ApplyHoldBatch(ctx, 8, b.ID, service.HoldBatchConfirmation{Digest: b.Digest, Verified: true, ConfirmDrained: true})
				require.Error(t, err)
				_, err = r.WaiveBalanceHolds(ctx, 7, 42, w)
				require.Error(t, err)
				assertProtectedBalanceState(t, db, "1", "0.50000001", 2, 0)
			}
		})
	}
}

func TestHoldUsagePartitionAndTruncatePostgres(t *testing.T) {
	for _, method := range []string{"partition_drop", "truncate", "proof_only", "system_only", "unrelated_wallet"} {
		t.Run(method, func(t *testing.T) {
			r, db := batchFixture(t)
			ctx := t.Context()
			_, err := db.Exec(`UPDATE billing_balance_reservations SET hold_origin='{"key":778,"client":"retired","route":"/v1/responses"}', created_at=now()-interval '170 days' WHERE gateway_request_id='unknown'`)
			require.NoError(t, err)
			if method == "system_only" || method == "proof_only" {
				_, err = db.Exec(`UPDATE billing_balance_reservations SET hold_origin=NULL WHERE gateway_request_id='unknown'`)
				require.NoError(t, err)
			}
			if method == "system_only" {
				_, err = db.Exec(`INSERT INTO ops_system_logs VALUES('unknown',43,'retired',778)`)
				require.NoError(t, err)
			}
			if method == "partition_drop" {
				_, err = db.Exec(`ALTER TABLE usage_logs RENAME TO usage_logs_template;
                    CREATE TABLE usage_logs (LIKE usage_logs_template INCLUDING DEFAULTS) PARTITION BY RANGE(created_at);
                    CREATE TABLE usage_logs_202501 PARTITION OF usage_logs FOR VALUES FROM ('2025-01-01') TO ('2025-02-01');
                    CREATE TABLE usage_group_rollup_state(id int PRIMARY KEY,expired_before timestamptz);
                    INSERT INTO usage_group_rollup_state VALUES(1,'2025-02-01');`)
				require.NoError(t, err)
			}
			v, err := r.BalanceHoldDetails(ctx, 43, 0)
			require.NoError(t, err)
			orig := v.Items[1]
			require.Equal(t, "orphan", orig.ExceptionKind)
			if method == "proof_only" {
				require.NoError(t, r.saveReleaseProof(ctx, 43, []string{orig.ReservationID}, "never_sent", service.HoldProofKeys{APIKeyID: 778, ClientID: "retired"}))
			}
			uid, key := 43, 778
			if method == "unrelated_wallet" {
				uid, key = 42, 777
			}
			_, err = db.Exec(`INSERT INTO usage_logs(user_id,api_key_id,request_id,actual_cost,created_at) VALUES($1,$2,'client:retired',0.08,'2025-01-15')`, uid, key)
			require.NoError(t, err)
			if method == "partition_drop" {
				agg := newDashboardAggregationRepositoryWithSQL(db)
				require.NoError(t, agg.dropUsageLogsPartition(ctx, "usage_logs_202501"))
			} else {
				_, err = db.Exec(`TRUNCATE usage_logs`)
				require.NoError(t, err)
			}
			var n int
			require.NoError(t, db.QueryRow(`SELECT count(*) FROM usage_logs`).Scan(&n))
			require.Zero(t, n)
			require.NoError(t, db.QueryRow(`SELECT count(*) FROM billing_hold_retained_evidence WHERE source='usage_logs' AND reservation_id=$1`, orig.ReservationID).Scan(&n))
			if method == "unrelated_wallet" {
				require.Zero(t, n)
				return
			}
			require.Equal(t, 1, n)
			require.NoError(t, r.RecoverBalanceHolds(ctx))
			_, err = r.WaiveBalanceHolds(ctx, 7, 43, exceptionRequest(orig))
			require.Error(t, err)
			v, err = r.BalanceHoldDetails(ctx, 43, 0)
			require.NoError(t, err)
			require.Len(t, v.Items, 2)
			requireHoldBlocked(t, v.Items[1])
		})
	}
}

func TestHoldRetirementLockPostgres(t *testing.T) {
	r, db := batchFixture(t)
	ctx := t.Context()
	_, err := db.Exec(`INSERT INTO usage_logs(user_id,request_id,api_key_id,actual_cost) VALUES(42,'client:c1',777,0.08)`)
	require.NoError(t, err)
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer tx.Rollback()
	_, err = tx.Exec(`SELECT reservation_id FROM billing_balance_reservations WHERE reservation_id=$1 FOR UPDATE`, conflictHoldID)
	require.NoError(t, err)
	_, err = db.Exec(`DELETE FROM usage_logs`)
	require.True(t, isPostgresLockNotAvailable(err), "%v", err)
	require.NoError(t, tx.Rollback())
	var logs, markers int
	require.NoError(t, db.QueryRow(`SELECT (SELECT count(*) FROM usage_logs),(SELECT count(*) FROM billing_hold_retained_evidence)`).Scan(&logs, &markers))
	require.Equal(t, 1, logs)
	require.Zero(t, markers)
	// Once cleanup holds the row, no reviewer may take it for release.
	cleanup, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer cleanup.Rollback()
	_, err = cleanup.Exec(`DELETE FROM usage_logs`)
	require.NoError(t, err)
	_, err = db.Exec(`SELECT reservation_id FROM billing_balance_reservations WHERE reservation_id=$1 FOR UPDATE NOWAIT`, conflictHoldID)
	require.True(t, isPostgresLockNotAvailable(err), "%v", err)
	require.NoError(t, cleanup.Commit())
	page, err := r.BalanceHoldDetails(ctx, 42, 0)
	require.NoError(t, err)
	requireHoldBlocked(t, page.Items[0])
	require.True(t, page.Items[1].Reviewable)
}

func TestHoldRecoveryControlPostgres(t *testing.T) {
	r, db := batchFixture(t)
	ctx := t.Context()
	peer := &userRepository{sql: db}
	lease := uuid.New()
	status, err := HoldRecoveryControl(ctx, db, "recovery-status", uuid.Nil)
	require.NoError(t, err)
	require.False(t, status.PatrolOnly)
	_, err = HoldRecoveryControl(ctx, db, "recovery-pause", uuid.Nil)
	require.Error(t, err)
	status, err = HoldRecoveryControl(ctx, db, "recovery-pause", lease)
	require.NoError(t, err)
	require.True(t, status.PatrolOnly)
	require.Equal(t, lease.String(), status.Operation)
	_, err = HoldRecoveryControl(ctx, db, "recovery-pause", uuid.New())
	require.Error(t, err)
	_, err = HoldRecoveryControl(ctx, db, "recovery-resume", uuid.New())
	require.Error(t, err)
	// Proof persistence remains enabled even in patrol-only mode.
	require.ErrorIs(t, r.ReleaseProvenHolds(ctx, 42, []string{peerHoldID}, "never_sent"), service.ErrHoldRecoveryPaused)
	require.NoError(t, peer.RecoverBalanceHolds(ctx))
	var claims int
	require.NoError(t, db.QueryRow(`SELECT claims FROM billing_balance_release_proofs WHERE reservation_id=$1 AND completed_at IS NULL`, peerHoldID).Scan(&claims))
	require.Zero(t, claims)
	// Pre-upgrade workers calling the database function directly cannot bypass the switch.
	_, err = db.Exec(`SELECT modurelay_apply_hold_proofs(42,ARRAY[$1::uuid])`, peerHoldID)
	require.ErrorContains(t, err, "patrol-only")
	assertProtectedBalanceState(t, db, "1", "0.50000001", 2, 0)
	sample, _, err := peer.SampleHoldPatrol(ctx)
	require.NoError(t, err)
	require.True(t, sample.PatrolOnly)
	require.EqualValues(t, 1, sample.Pending)
	status, err = HoldRecoveryControl(ctx, db, "recovery-status", uuid.Nil)
	require.NoError(t, err)
	require.EqualValues(t, 1, status.Pending)
	// Paid settlement must not depend on this interlock.
	_, err = NewUsageBillingRepository(nil, db).Apply(ctx, &service.UsageBillingCommand{UserID: 42, APIKeyID: 777, RequestID: "client:c1", BalanceCost: 0.12, BalanceReservationID: conflictHoldID})
	require.NoError(t, err)
	assertProtectedBalanceState(t, db, "0.88", "0.2", 1, 1)
	status, err = HoldRecoveryControl(ctx, db, "recovery-resume", lease)
	require.NoError(t, err)
	require.False(t, status.PatrolOnly)
	require.NoError(t, peer.RecoverBalanceHolds(ctx))
	assertProtectedBalanceState(t, db, "0.88", "0", 0, 1)
	_, err = HoldRecoveryControl(ctx, db, "recovery-pause", uuid.New())
	require.NoError(t, err)
	_, err = HoldRecoveryControl(ctx, db, "recovery-resume", lease)
	require.Error(t, err)
	var completed int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM billing_hold_recovery_pauses WHERE paused_by=session_user AND resumed_by=session_user AND resumed_at IS NOT NULL`).Scan(&completed))
	require.Equal(t, 1, completed)
}

func TestHoldRecoveryControlBarrierPostgres(t *testing.T) {
	r, db := batchFixture(t)
	ctx := t.Context()
	require.NoError(t, r.saveReleaseProof(ctx, 42, []string{peerHoldID}, "never_sent"))
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer tx.Rollback()
	_, err = tx.Exec(`SELECT modurelay_apply_hold_proofs(42,ARRAY[$1::uuid])`, peerHoldID)
	require.NoError(t, err)
	// A control change may not acknowledge pause before an earlier decision commits.
	var available bool
	require.NoError(t, db.QueryRow(`SELECT pg_try_advisory_xact_lock(hashtextextended('hold-recovery-control',0))`).Scan(&available))
	require.False(t, available)
	require.NoError(t, tx.Rollback())
	_, err = HoldRecoveryControl(ctx, db, "recovery-pause", uuid.New())
	require.NoError(t, err)
	require.NoError(t, r.RecoverBalanceHolds(ctx))
	assertProtectedBalanceState(t, db, "1", "0.50000001", 2, 0)
}

func TestHoldPreRetentionSnapshotsPostgres(t *testing.T) {
	r, db := batchFixture(t)
	ctx := t.Context()
	_, err := db.Exec(`UPDATE billing_balance_reservations SET created_at=now()-interval '4 days' WHERE user_id=43;
        UPDATE ops_error_logs SET request_path='/v1/other' WHERE request_id='third'`)
	require.NoError(t, err)
	previous := strings.Replace(inspectBalanceHoldsSQL, "'retention_version',336,", "'retention_version',334,", 1)
	require.NotEqual(t, inspectBalanceHoldsSQL, previous)
	cutoff := time.Now().Add(-2 * time.Hour)
	old, err := queryBalancePage(ctx, db, previous, 43, cutoff, nil, true, 0, 21)
	require.NoError(t, err)
	current, err := r.BalanceHoldDetails(ctx, 43, 0)
	require.NoError(t, err)
	require.NotEmpty(t, old[0].WaiverSnapshot)
	require.NotEmpty(t, current.Items[0].WaiverSnapshot)
	require.NotEqual(t, old[0].WaiverSnapshot, current.Items[0].WaiverSnapshot)
	require.NotEmpty(t, old[1].ExceptionSnapshot)
	require.NotEmpty(t, current.Items[1].ExceptionSnapshot)
	_, err = r.WaiveBalanceHolds(ctx, 7, 43, exceptionRequest(old[1]))
	require.Error(t, err)
	original, err := queryBalancePage(ctx, db, previous, 42, cutoff, nil, true, 0, 21)
	require.NoError(t, err)
	page, err := r.BalanceHoldDetails(ctx, 42, 0)
	require.NoError(t, err)
	require.NotEmpty(t, original[0].ReviewSnapshot)
	require.NotEqual(t, original[0].ReviewSnapshot, page.Items[0].ReviewSnapshot)
	_, err = r.WaiveBalanceHolds(ctx, 7, 43, exceptionRequest(current.Items[1]))
	require.NoError(t, err)
}

func TestHoldOpsPartialCleanupPostgres(t *testing.T) {
	db := recoveryFixture(t)
	ctx := t.Context()
	_, err := db.Exec(`INSERT INTO ops_system_logs(user_id,request_id) SELECT 42,'log-'||n FROM generate_series(1,515) n;
        INSERT INTO ops_system_logs(user_id,request_id) VALUES(43,'other');
        CREATE FUNCTION fail_second_batch() RETURNS trigger LANGUAGE plpgsql AS $$
        BEGIN IF OLD.request_id='log-514' THEN RAISE EXCEPTION 'injected cleanup failure'; END IF; RETURN OLD; END $$;
        CREATE TRIGGER fail_cleanup BEFORE DELETE ON ops_system_logs FOR EACH ROW EXECUTE FUNCTION fail_second_batch()`)
	require.NoError(t, err)
	repo := &opsRepository{db: db}
	uid := int64(42)
	filter := &service.OpsSystemLogCleanupFilter{UserID: &uid}
	n, err := repo.DeleteSystemLogs(ctx, filter)
	require.ErrorContains(t, err, "injected cleanup failure")
	require.EqualValues(t, 512, n)
	_, err = db.Exec(`DROP TRIGGER fail_cleanup ON ops_system_logs`)
	require.NoError(t, err)
	n, err = repo.DeleteSystemLogs(ctx, filter)
	require.NoError(t, err)
	require.EqualValues(t, 3, n)
	n, err = repo.DeleteSystemLogs(ctx, filter)
	require.NoError(t, err)
	require.Zero(t, n)
	var other int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM ops_system_logs WHERE user_id=43`).Scan(&other))
	require.Equal(t, 1, other)
}
