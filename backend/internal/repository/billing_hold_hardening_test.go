package repository

import (
	"bytes"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestHoldProofRetryAndReplayPostgres(t *testing.T) {
	db := recoveryFixture(t)
	r := &userRepository{sql: db}
	ctx := t.Context()
	id := uuid.NewString()
	ids := []string{id}
	ok, err := r.ReserveDurableBalance(ctx, 42, id, "first", decimal.RequireFromString("0.25"), decimal.Zero, false)
	require.NoError(t, err)
	require.True(t, ok)
	_, err = db.Exec(`CREATE SEQUENCE fault_sequence;
 CREATE FUNCTION transient_error() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF nextval('fault_sequence')<3 THEN RAISE EXCEPTION 'transient' USING ERRCODE='40001'; END IF; RETURN NEW; END $$;
 CREATE TRIGGER transient BEFORE INSERT ON billing_balance_release_proofs FOR EACH ROW EXECUTE FUNCTION transient_error()`)
	require.NoError(t, err)
	require.NoError(t, r.saveReleaseProof(ctx, 42, ids, "never_sent"))
	require.NoError(t, r.saveReleaseProof(ctx, 42, ids, "never_sent"), "retry after unknown acknowledgement")
	require.Error(t, r.saveReleaseProof(ctx, 42, ids, "all_rejected"))
	require.NoError(t, r.ReleaseProvenHolds(ctx, 42, ids, "never_sent"))
	require.NoError(t, r.ReleaseProvenHolds(ctx, 42, ids, "never_sent"))
	require.Error(t, r.ReleaseProvenHolds(ctx, 42, ids, "all_rejected"))
	assertProtectedBalanceState(t, db, "1", "0", 0, 0)
}
func TestHoldProofFastAndDelayedGuardsPostgres(t *testing.T) {
	db := recoveryFixture(t)
	r := &userRepository{sql: db}
	ctx := t.Context()
	id := uuid.NewString()
	ids := []string{id}
	ok, err := r.ReserveDurableBalance(ctx, 42, id, "bad", decimal.RequireFromString("0.25"), decimal.Zero, false)
	require.NoError(t, err)
	require.True(t, ok)
	for _, fault := range []string{`UPDATE billing_balance_reservation_totals SET reserved_usd=0.35`, `UPDATE users SET ops_ledger_coverage_gap=true WHERE id=42`, `UPDATE users SET ops_balance_expected=2 WHERE id=42`} {
		_, err = db.Exec(fault)
		require.NoError(t, err)
		require.Error(t, r.ReleaseProvenHolds(ctx, 42, ids, "never_sent"), fault)
		require.Error(t, r.RecoverBalanceHolds(ctx), fault)
		var n int
		require.NoError(t, db.QueryRow(`SELECT count(*) FROM billing_balance_release_proofs WHERE completed_at IS NULL`).Scan(&n))
		require.Equal(t, 1, n)
		_, err = db.Exec(`UPDATE billing_balance_reservation_totals SET reserved_usd=0.25;UPDATE users SET ops_ledger_coverage_gap=false,ops_balance_expected=balance WHERE id=42;UPDATE billing_balance_release_proofs SET next_check_at=now()`)
		require.NoError(t, err)
	}
	require.NoError(t, r.RecoverBalanceHolds(ctx))
	assertProtectedBalanceState(t, db, "1", "0", 0, 0)
}

func TestHoldPatrolWithoutProofPostgres(t *testing.T) {
	r, db := batchFixture(t)
	ctx := t.Context()
	_, err := db.Exec(`ALTER TABLE billing_balance_release_proofs ADD CONSTRAINT simulate_failure CHECK(user_id<>42);
        UPDATE users SET balance=0.4 WHERE id=42;
        UPDATE billing_balance_reservations SET deferred_api_key_id=778,deferred_request_id='video' WHERE gateway_request_id='unknown';`)
	require.NoError(t, err)
	require.Error(t, r.ReleaseProvenHolds(ctx, 42, []string{"10000000-0000-4000-8000-000000000001"}, "never_sent"))
	require.NoError(t, r.saveReleaseProof(ctx, 43, []string{"10000000-0000-4000-8000-000000000003"}, "never_sent"))
	_, err = db.Exec(`UPDATE billing_balance_release_proofs SET claims=3,created_at=now()-interval '20 minutes'`)
	require.NoError(t, err)
	sample, fresh, err := r.SampleHoldPatrol(ctx)
	require.NoError(t, err)
	require.True(t, fresh)
	require.EqualValues(t, 4, sample.Aged)
	require.Equal(t, "0.90000001", sample.AgedUSD)
	require.EqualValues(t, 2, sample.MissingProof)
	require.Equal(t, "0.50000001", sample.MissingUSD)
	require.EqualValues(t, 1, sample.BlockedUsers)
	require.EqualValues(t, 1, sample.Pending)
	require.EqualValues(t, 1, sample.Repeated)
	require.GreaterOrEqual(t, sample.OldestPending, int64(1200))
	require.GreaterOrEqual(t, sample.OldestSeconds, int64(86400))
	cached, fresh, err := (&userRepository{sql: db}).SampleHoldPatrol(ctx)
	require.NoError(t, err)
	require.False(t, fresh)
	require.Equal(t, sample, cached)
	var n int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM billing_balance_reservations`).Scan(&n))
	require.Equal(t, 4, n)
}

func TestHoldStatementAndStaleReviewPostgres(t *testing.T) {
	r, db := batchFixture(t)
	ctx := t.Context()
	header := "upstream_request_id,verdict,evidence_ref\n"
	submit := func(account int64, body string, want int64) {
		n, err := ImportHoldStatement(ctx, db, account, strings.NewReader(header+body), true)
		require.NoError(t, err)
		require.Equal(t, want, n)
	}
	current := func() service.HoldBatchRow {
		scan, err := r.ScanHoldBatch(ctx, 7, service.HoldCursor{})
		require.NoError(t, err)
		return scan.Items[0]
	}
	for _, body := range []string{"", "one,0,case1", "one,unknown,case1", "one,unbilled,case\ntwo,unsupported,case2"} {
		_, err := ImportHoldStatement(ctx, db, 55, strings.NewReader(header+body), true)
		require.Error(t, err)
	}
	old := current()
	require.True(t, old.Reviewable)
	b, err := r.PrepareHoldBatch(ctx, 7, batchSelection(t, r))
	require.NoError(t, err)
	one := "try-1,unbilled,proof-one\n"
	_, err = ImportHoldStatement(ctx, nil, 55, strings.NewReader(header+one), false)
	require.NoError(t, err)
	submit(56, one, 1)
	require.Empty(t, current().ProviderCheck, "different upstream account")
	submit(55, one, 1)
	submit(55, one, 0)
	require.Equal(t, "provider_partial", current().Disposition)
	require.False(t, current().Reviewable)
	submit(56, "try-2,unbilled,proof-two\n", 1)
	matched := current()
	require.True(t, matched.Reviewable)
	require.Equal(t, "provider_unbilled", matched.ProviderCheck)
	var report bytes.Buffer
	require.NoError(t, ReconcileHoldStatements(ctx, db, &report))
	require.Contains(t, report.String(), `"provider_unbilled":1`)
	require.Contains(t, report.String(), `"no_match":3`)
	require.Contains(t, report.String(), `"type":"summary"`)
	require.NotContains(t, report.String(), "snapshot")
	require.NotEqual(t, old.Snapshot, matched.Snapshot)
	require.Contains(t, string(matched.Attempts), "proof-one")
	_, err = r.ApplyHoldBatch(ctx, 8, b.ID, service.HoldBatchConfirmation{Verified: true, ConfirmDrained: true, Digest: b.Digest})
	require.Error(t, err)
	submit(55, "try-1,billed,charge-one\n", 1)
	require.Equal(t, "provider_conflict", current().Disposition)
	require.False(t, current().Reviewable)
	checkBatchState(t, db, false)
}

func TestHoldStatementBilledPostgres(t *testing.T) {
	r, db := batchFixture(t)
	ctx := t.Context()
	_, err := ImportHoldStatement(ctx, db, 56, strings.NewReader("upstream_request_id,verdict,evidence_ref\ntry-2,billed,ticket-55\n"), true)
	require.NoError(t, err)
	details, err := r.BalanceHoldDetails(ctx, 42, 0)
	require.NoError(t, err)
	require.Equal(t, "provider_billed", details.Items[0].Disposition)
	require.False(t, details.Items[0].Reviewable)
	require.Empty(t, details.Items[0].ReviewSnapshot)
	checkBatchState(t, db, false)
}

func TestHoldArchivePreservesOpenAndManualIdentityPostgres(t *testing.T) {
	r, db := batchFixture(t)
	ctx := t.Context()
	ddl, err := migrations.FS.ReadFile("320_hold_history_indexes_notx.sql")
	require.NoError(t, err)
	for _, stmt := range splitSQLStatements(string(ddl)) {
		if strings.TrimSpace(stmt) != "" {
			_, err = db.Exec(stmt)
			require.NoError(t, err)
		}
	}
	b, err := r.PrepareHoldBatch(ctx, 7, batchSelection(t, r))
	require.NoError(t, err)
	confirm := service.HoldBatchConfirmation{Digest: b.Digest, Verified: true, ConfirmDrained: true}
	_, err = r.ApplyHoldBatch(ctx, 8, b.ID, confirm)
	require.NoError(t, err)
	require.NoError(t, r.saveReleaseProof(ctx, 43, []string{"10000000-0000-4000-8000-000000000004"}, "never_sent"))
	_, err = db.Exec(`UPDATE billing_balance_release_proofs SET created_at=now()-interval '1 year';
       UPDATE billing_balance_review_audit SET created_at=now()-interval '1 year';
       INSERT INTO billing_balance_release_proofs(user_id,reservation_id,amount_usd,gateway_request_id,held_at,proof_kind,completed_at,outcome)
        VALUES(42,'30000000-0000-4000-8000-000000000005',0.2,'old',now()-interval '1 year','all_rejected',now()-interval '100 days','released'),
        (42,'30000000-0000-4000-8000-000000000006',0.2,'new',now(),'never_sent',now(),'released')`)
	require.NoError(t, err)
	cutoff := time.Now().Add(-91 * 24 * time.Hour)
	_, err = ArchiveHoldHistory(ctx, db, time.Now(), true)
	require.Error(t, err)
	preview, err := ArchiveHoldHistory(ctx, db, cutoff, false)
	require.NoError(t, err)
	require.Equal(t, HoldArchiveResult{Proofs: 1, Receipts: 3}, preview)
	_, err = db.Exec(`ALTER TABLE billing_hold_review_archive ADD CONSTRAINT reject_copy CHECK(user_id<>43)`)
	require.NoError(t, err)
	_, err = ArchiveHoldHistory(ctx, db, cutoff, true)
	require.Error(t, err)
	_, err = db.Exec(`ALTER TABLE billing_hold_review_archive DROP CONSTRAINT reject_copy`)
	require.NoError(t, err)
	result, err := ArchiveHoldHistory(ctx, db, cutoff, true)
	require.NoError(t, err)
	require.Equal(t, preview, result)
	empty, err := ArchiveHoldHistory(ctx, db, cutoff, true)
	require.NoError(t, err)
	require.Equal(t, HoldArchiveResult{}, empty)
	var active, online int
	require.NoError(t, db.QueryRow(`SELECT count(*) FILTER(WHERE completed_at IS NULL),count(*) FROM billing_balance_release_proofs`).Scan(&active, &online))
	require.Equal(t, 1, active)
	require.Equal(t, 2, online)
	_, err = r.ApplyHoldBatch(ctx, 8, b.ID, confirm)
	require.NoError(t, err)
	checkBatchState(t, db, true)
}

func TestHoldMassFailureAcrossReplicasPostgres(t *testing.T) {
	db := recoveryFixture(t)
	ctx := t.Context()
	repo := &userRepository{sql: db}
	const users = 32
	const perUser = 128
	_, err := db.Exec(`INSERT INTO users(id,balance) SELECT i,10 FROM generate_series(100,131) i;
      INSERT INTO billing_balance_reservation_totals SELECT i,1.28 FROM generate_series(100,131) i;
      INSERT INTO billing_balance_reservations(user_id,reservation_id,amount_usd,gateway_request_id,created_at)
      SELECT u,gen_random_uuid(),0.01,'req-'||u||'-'||i,now()-interval '4 hours' FROM generate_series(100,131) u,generate_series(1,128) i;
      INSERT INTO billing_balance_release_proofs(user_id,reservation_id,amount_usd,gateway_request_id,held_at,proof_kind)
      SELECT user_id,reservation_id,amount_usd,gateway_request_id,created_at,'never_sent' FROM billing_balance_reservations
      WHERE split_part(gateway_request_id,'-',3)::int<=96`)
	require.NoError(t, err)
	tx, err := db.Begin()
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.Exec(`SELECT pg_advisory_xact_lock(`+billingBalanceHoldLock+`)`, 100)
	require.NoError(t, err)
	start := time.Now()
	var busy atomic.Int32
	run := func() {
		var wg sync.WaitGroup
		for range 4 {
			wg.Go(func() {
				peer := &userRepository{sql: db}
				for range 2 {
					err := peer.RecoverBalanceHolds(ctx)
					if err != nil {
						if !strings.Contains(err.Error(), service.ErrDurableBalanceWalletLockBusy.Error()) {
							t.Errorf("recovery: %v", err)
						}
						busy.Add(1)
					}
				}
			})
		}
		wg.Wait()
	}
	run()
	require.NoError(t, tx.Rollback())
	require.Positive(t, busy.Load())
	// Simulate successive lease expirations without sleeping for minutes.
	for range 7 {
		_, err = db.Exec(`UPDATE billing_balance_release_proofs SET next_check_at=now() WHERE completed_at IS NULL`)
		require.NoError(t, err)
		require.NoError(t, repo.RecoverBalanceHolds(ctx))
		var pending int
		require.NoError(t, db.QueryRow(`SELECT count(*) FROM billing_balance_release_proofs WHERE completed_at IS NULL`).Scan(&pending))
		if pending == 0 {
			break
		}
	}
	var valid, receipts, unique int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM users u JOIN billing_balance_reservation_totals t ON t.user_id=u.id
      WHERE u.id>=100 AND u.balance=10 AND t.reserved_usd=0.32 AND (SELECT sum(amount_usd) FROM billing_balance_reservations WHERE user_id=u.id)=0.32`).Scan(&valid))
	require.Equal(t, users, valid)
	require.NoError(t, db.QueryRow(`SELECT count(*),count(DISTINCT reservation_id) FROM billing_balance_release_proofs WHERE outcome='released'`).Scan(&receipts, &unique))
	require.Equal(t, users*96, receipts)
	require.Equal(t, receipts, unique)
	t.Logf("%d holds, 4 replica workers, %d verified receipts, %d unproven preserved; elapsed=%s", users*perUser, receipts, users*32, time.Since(start))
}

func TestHoldReviewLargeWalletPostgres(t *testing.T) {
	r, db := batchFixture(t)
	ctx := t.Context()
	_, err := db.Exec(`INSERT INTO billing_balance_reservations(user_id,reservation_id,amount_usd,gateway_request_id,created_at)
       SELECT 42,gen_random_uuid(),0.00000001,'no-bill-'||i,now()-interval '4 hours' FROM generate_series(1,60000) i;
       UPDATE billing_balance_reservation_totals SET reserved_usd=reserved_usd+0.0006 WHERE user_id=42;
       CREATE INDEX ops_hold_test_req ON ops_error_logs(request_id); ANALYZE billing_balance_reservations;`)
	require.NoError(t, err)
	started := time.Now()
	page, err := r.BalanceHoldDetails(ctx, 42, 0)
	require.NoError(t, err)
	require.Len(t, page.Items, 20)
	require.True(t, page.More)
	require.True(t, page.Items[0].Reviewable)
	require.Equal(t, "0.50060001", page.Items[0].ReservedTotal)
	detailsDuration := time.Since(started)
	started = time.Now()
	scan, err := r.ScanHoldBatch(ctx, 7, service.HoldCursor{})
	require.NoError(t, err)
	require.Len(t, scan.Items, 100)
	require.NotNil(t, scan.Next)
	t.Logf("60002 holds in one wallet: details=%s batch scan=%s", detailsDuration, time.Since(started))
	_, err = db.Exec(`UPDATE billing_balance_reservations SET gateway_request_id='first' WHERE gateway_request_id='no-bill-47000'`)
	require.NoError(t, err)
	page, err = r.BalanceHoldDetails(ctx, 42, 0)
	require.NoError(t, err)
	require.Equal(t, "ambiguous_request", page.Items[0].Disposition)
}

// Measures reservation + positive proof + guarded release, not gateway
// throughput. Verify the full set of receipts outside the measured loop.
func BenchmarkHoldReleaseGuardedPostgres(b *testing.B) {
	db := recoveryFixture(b)
	ctx := b.Context()
	r := &userRepository{sql: db}
	ddl, err := migrations.FS.ReadFile("320_hold_history_indexes_notx.sql")
	require.NoError(b, err)
	for _, stmt := range splitSQLStatements(string(ddl)) {
		if strings.TrimSpace(stmt) != "" {
			_, err = db.Exec(stmt)
			require.NoError(b, err)
		}
	}
	amount := decimal.RequireFromString("0.0025")
	for b.Loop() {
		id := uuid.NewString()
		ok, err := r.ReserveDurableBalance(ctx, 42, id, id, amount, decimal.Zero, false)
		require.NoError(b, err)
		require.True(b, ok)
		require.NoError(b, r.ReleaseProvenHolds(ctx, 42, []string{id}, "never_sent"))
	}
	var valid bool
	require.NoError(b, db.QueryRow(`SELECT (SELECT balance FROM users WHERE id=42)=1 AND
    (SELECT reserved_usd FROM billing_balance_reservation_totals WHERE user_id=42)=0 AND NOT EXISTS(SELECT 1 FROM billing_balance_reservations)
    AND (SELECT count(*) FROM billing_balance_release_proofs WHERE outcome='released')=$1`, b.N).Scan(&valid))
	require.True(b, valid)
}

// Exercise actual runtime wiring: all three foreground writes fail, then the
// bounded compensation worker retries the original decision after recovery.
func TestHoldProofRuntimeCompensationPostgres(t *testing.T) {
	db := recoveryFixture(t)
	ctx := t.Context()
	_, err := db.Exec(`CREATE SEQUENCE transient_steps;
        CREATE FUNCTION reject_first_three() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
        IF nextval('transient_steps')<=3 THEN RAISE EXCEPTION 'writer unavailable' USING ERRCODE='40001'; END IF;
        RETURN NEW; END $$;
        CREATE TRIGGER stop_foreground BEFORE INSERT ON billing_balance_release_proofs FOR EACH ROW EXECUTE FUNCTION reject_first_three()`)
	require.NoError(t, err)
	cfg := &config.Config{}
	cfg.Database.MaxOpenConns = 16
	cfg.Billing.InflightReservation = config.InflightReservationConfig{Enabled: true, EnforceBalanceLimitOnFirstReservation: true}
	svc := service.ProvideBillingCacheService(nil, &userRepository{sql: db}, nil, nil, nil, nil, cfg, nil, nil)
	t.Cleanup(svc.Stop)
	h, err := svc.ReserveInflight(ctx, &service.User{ID: 42}, nil, nil, 0.32)
	require.NoError(t, err)
	h.HandlerDone()
	assertProtectedBalanceState(t, db, "1", "0.32", 1, 0)
	require.Eventually(t, func() bool {
		var ok bool
		return db.QueryRow(`SELECT count(*)=1 FROM billing_balance_release_proofs WHERE outcome='released' AND user_id=42 AND proof_kind='never_sent'`).Scan(&ok) == nil && ok
	}, 12*time.Second, 100*time.Millisecond)
	assertProtectedBalanceState(t, db, "1", "0", 0, 0)
}

func TestHoldLegacyReportCannotApprovePostgres(t *testing.T) {
	db := durableReservationTestDB(t)
	raw, err := migrations.FS.ReadFile("311_billing_usage_settlement.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(raw))
	require.NoError(t, err)
	_, err = db.Exec(`ALTER TABLE usage_logs ADD COLUMN upstream_request_id varchar(128);
    CREATE TABLE ops_error_logs(id bigserial PRIMARY KEY,user_id bigint,api_key_id bigint,request_id text,client_request_id text,request_path text,status_code int,upstream_status_code int,upstream_errors jsonb,error_phase text,created_at timestamptz default now()-interval '20 hours');
    INSERT INTO billing_balance_reservation_totals VALUES(42,0.3);
    INSERT INTO billing_balance_reservations(user_id,reservation_id,amount_usd,gateway_request_id,created_at) VALUES(42,gen_random_uuid(),0.3,'prior',now()-interval '1 day');
    INSERT INTO ops_error_logs(user_id,api_key_id,request_id,request_path,status_code,error_phase) VALUES(42,1,'prior','/v1/responses',400,'request')`)
	require.NoError(t, err)
	rows, err := InspectBalanceHolds(t.Context(), db, 42, time.Now().Add(-2*time.Hour))
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.False(t, rows[0].Reviewable)
	require.Empty(t, rows[0].ReviewSnapshot)
	require.Equal(t, "upgrade_required", rows[0].Disposition)
}
