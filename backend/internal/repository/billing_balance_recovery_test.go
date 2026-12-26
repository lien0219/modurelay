package repository

import (
	"context"
	"database/sql"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func recoveryFixture(t testing.TB) *sql.DB {
	t.Helper()
	db := recoveryBeforeLateFixture(t)
	applyLateMigration(t, db)
	for _, name := range []string{"323_hold_platform_waivers.sql", "324_hold_single_admin_confirmation.sql", "325_hold_admin_wallet_release.sql", "327_balance_hold_exceptions.sql", "329_hold_financial_fences.sql", "330_hold_recovery_fences.sql", "331_hold_admission_maintenance.sql", "333_hold_evidence_consistency.sql", "334_hold_usage_retention.sql", "335_hold_recovery_control.sql", "336_hold_late_usage_keys.sql"} {
		ddl, err := migrations.FS.ReadFile(name)
		require.NoError(t, err)
		_, err = db.Exec(string(ddl))
		require.NoError(t, err)
	}
	return db
}

func applyLateMigration(t testing.TB, db *sql.DB) {
	t.Helper()
	ddl, err := migrations.FS.ReadFile("322_hold_late_statements.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(ddl))
	require.NoError(t, err)
}

func recoveryBeforeLateFixture(t testing.TB) *sql.DB {
	db := durableReservationTestDB(t)
	_, err := db.Exec(`ALTER TABLE usage_logs ADD COLUMN IF NOT EXISTS upstream_request_id varchar(128);
    CREATE TABLE ops_error_logs(id bigserial PRIMARY KEY,user_id bigint,api_key_id bigint,request_id text,client_request_id text,request_path text,status_code int,upstream_status_code int,upstream_errors jsonb,error_phase text,created_at timestamptz default now()-interval '22 hours');
    CREATE INDEX fixture_error_request ON ops_error_logs(request_id);
    CREATE TABLE ops_system_logs(request_id text,user_id bigint,client_request_id text,api_key_id bigint,id bigserial PRIMARY KEY);
    CREATE INDEX fixture_sys_request ON ops_system_logs(request_id);
    ALTER TABLE usage_logs ADD COLUMN user_id bigint, ADD COLUMN subscription_id bigint, ADD COLUMN billing_type smallint DEFAULT 0, ADD COLUMN created_at timestamptz DEFAULT now(), ADD COLUMN model text,
      ADD COLUMN input_tokens int, ADD COLUMN output_tokens int, ADD COLUMN cache_read_tokens int, ADD COLUMN cache_creation_tokens int,
      ADD COLUMN image_count int, ADD COLUMN video_count int, ADD COLUMN rate_multiplier numeric, ADD COLUMN total_cost numeric,
      ADD COLUMN image_input_tokens int, ADD COLUMN image_output_tokens int, ADD COLUMN account_id bigint,
      ADD COLUMN cache_creation_5m_tokens int DEFAULT 0,ADD COLUMN cache_creation_1h_tokens int DEFAULT 0,
      ADD COLUMN cache_creation_30m_tokens int DEFAULT 0,ADD COLUMN cache_creation_12h_tokens int DEFAULT 0;`)
	require.NoError(t, err)
	for _, name := range []string{"311_billing_usage_settlement.sql", "315_billing_balance_review_audit.sql", "316_balance_release_recovery.sql", "317_balance_review_batches.sql", "318_balance_recovery_guard.sql", "319_balance_hold_operations.sql", "321_hold_conflict_quarantine.sql"} {
		raw, err := migrations.FS.ReadFile(name)
		require.NoError(t, err)
		_, err = db.Exec(string(raw))
		require.NoError(t, err)
	}
	return db
}

func TestHoldDenialCausePostgres(t *testing.T) {
	db := durableReservationTestDB(t)
	a, b := newProtectedBalanceService(t, db, nil), newProtectedBalanceService(t, db, nil)
	u := &service.User{ID: 42}
	ctx := t.Context()
	h, err := a.ReserveInflight(ctx, u, nil, nil, .8)
	require.NoError(t, err)
	defer h.HandlerDone()
	_, err = b.ReserveInflight(ctx, u, nil, nil, .3)
	require.ErrorIs(t, err, service.ErrBalanceReserved)
	_, err = b.ReserveInflight(ctx, u, nil, nil, 2)
	require.ErrorIs(t, err, service.ErrInsufficientBalance)
	require.NotErrorIs(t, err, service.ErrBalanceReserved)
	r := &userRepository{sql: db}
	decisions, err := r.ReserveDurableBalanceBatch(ctx, u.ID, decimal.Zero, []service.DurableBalanceBatchItem{holdBatchItem("0.3"), holdBatchItem("1.1")})
	require.NoError(t, err)
	require.Equal(t, []service.DurableBalanceBatchDecision{service.DurableBalanceBatchReserved, service.DurableBalanceBatchInsufficient}, decisions)
}

func TestHoldRecoveryAcrossInstancesPostgres(t *testing.T) {
	db := recoveryFixture(t)
	ctx := t.Context()
	repo := &userRepository{sql: db}
	peer := &userRepository{sql: db}
	create := func(label string) string {
		id := uuid.NewString()
		ok, err := repo.ReserveDurableBalance(ctx, 42, id, label, decimal.RequireFromString("0.15"), decimal.Zero, false)
		require.NoError(t, err)
		require.True(t, ok)
		return id
	}
	safe, unknown, video, job := create("safe"), create("unknown"), create("video"), create("job")
	_, err := db.Exec(`UPDATE billing_balance_reservations SET created_at=now()-interval '3 days'`)
	require.NoError(t, err)
	require.NoError(t, repo.saveReleaseProof(ctx, 42, []string{safe, video, job}, "never_sent"))
	require.NoError(t, repo.BindDeferredVideoReservation(ctx, 42, video, 4, "video-task"))
	_, err = db.Exec(`INSERT INTO billing_usage_settlement_jobs(user_id,reservation_id,request_id,api_key_id,fingerprint,payload) VALUES(42,$1,'job',4,'abc','{}')`, job)
	require.NoError(t, err)
	var wg sync.WaitGroup
	ch := make(chan error, 2)
	for _, r := range []*userRepository{repo, peer} {
		wg.Go(func() { ch <- r.RecoverBalanceHolds(ctx) })
	}
	wg.Wait()
	close(ch)
	for err := range ch {
		require.NoError(t, err)
	}
	require.NoError(t, peer.RecoverBalanceHolds(ctx))
	assertProtectedBalanceState(t, db, "1", "0.45", 3, 0)
	var kept, receipts int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM billing_balance_reservations WHERE reservation_id IN ($1,$2,$3)`, unknown, video, job).Scan(&kept))
	require.Equal(t, 3, kept)
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM billing_balance_release_proofs WHERE completed_at IS NOT NULL AND reservation_id=$1`, safe).Scan(&receipts))
	require.Equal(t, 1, receipts)
}

func TestRedisBalanceSnapshotExpiry(t *testing.T) {
	_, cache, _ := newInflightTestEnv(t, true, 60, 5)
	ctx := context.Background()
	ok, _, err := cache.ReserveInflightBalance(ctx, 42, "hold", .45, 5, time.Minute, service.InflightBalanceReservationPolicy{})
	require.NoError(t, err)
	require.True(t, ok)
	view, err := cache.ReadInflightHolds(ctx, 42, 0, 20)
	require.NoError(t, err)
	require.EqualValues(t, 1, view.Count)
	require.Equal(t, "0.45000000", view.Reserved)
	require.Len(t, view.Items, 1)
	z, _ := billingInflightKeys(42)
	require.NoError(t, cache.rdb.ZAdd(ctx, z, redis.Z{Member: "hold", Score: 1}).Err())
	view, err = cache.ReadInflightHolds(ctx, 42, 0, 20)
	require.NoError(t, err)
	require.Zero(t, view.Count)
	require.Equal(t, "0.00000000", view.Reserved)
	require.EqualValues(t, 1, cache.rdb.ZCard(ctx, z).Val())
}

func TestHoldRecoveryAfterInterruptedReleasePostgres(t *testing.T) {
	db := recoveryFixture(t)
	repo := &userRepository{sql: db}
	ctx := t.Context()
	cfg := &config.Config{}
	cfg.Database.MaxOpenConns = 16
	cfg.Billing.InflightReservation = config.InflightReservationConfig{Enabled: true, EnforceBalanceLimitOnFirstReservation: true}
	svc := service.ProvideBillingCacheService(nil, repo, nil, nil, nil, nil, cfg, nil, nil)
	t.Cleanup(svc.Stop)
	hold, err := svc.ReserveInflight(ctx, &service.User{ID: 42}, nil, nil, .3)
	require.NoError(t, err)
	blocker, err := db.Begin()
	require.NoError(t, err)
	defer func() { _ = blocker.Rollback() }()
	_, err = blocker.Exec(`SELECT pg_advisory_xact_lock(`+billingBalanceHoldLock+`)`, 42)
	require.NoError(t, err)
	hold.HandlerDone()
	svc.Stop()
	require.NoError(t, blocker.Rollback())
	assertProtectedBalanceState(t, db, "1", "0.3", 1, 0)
	_, err = db.Exec(`UPDATE billing_balance_release_proofs SET next_check_at=now()`)
	require.NoError(t, err)
	peer := service.ProvideBillingCacheService(nil, &userRepository{sql: db}, nil, nil, nil, nil, cfg, nil, nil)
	t.Cleanup(peer.Stop)
	require.Eventually(t, func() bool {
		var n int
		return db.QueryRow(`SELECT count(*) FROM billing_balance_release_proofs WHERE outcome='released'`).Scan(&n) == nil && n == 1
	}, 3*time.Second, 20*time.Millisecond)
	assertProtectedBalanceState(t, db, "1", "0", 0, 0)
}

func TestLiveRedisHoldSnapshot(t *testing.T) {
	addr := os.Getenv("MODURELAY_ADAPTIVE_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("requires isolated Redis")
	}
	client := redis.NewClient(&redis.Options{Addr: addr, DB: 14})
	t.Cleanup(func() { _ = client.Close() })
	ctx := t.Context()
	cache := &billingCache{rdb: client}
	uid := time.Now().UnixNano()
	id := uuid.NewString()
	ok, _, err := cache.ReserveInflightBalance(ctx, uid, id, 0.00001207, 1, time.Minute, service.InflightBalanceReservationPolicy{})
	require.NoError(t, err)
	require.True(t, ok)
	view, err := cache.ReadInflightHolds(ctx, uid, 0, 20)
	require.NoError(t, err)
	require.Equal(t, "0.00001207", view.Reserved)
	require.Len(t, view.Items, 1)
	require.Equal(t, id, view.Items[0].ReservationID)
	require.NoError(t, cache.ReleaseInflightBalance(ctx, uid, id))
	view, err = cache.ReadInflightHolds(ctx, uid, 0, 0)
	require.NoError(t, err)
	require.Zero(t, view.Count)
}

func TestHoldRecoveryRechecksAmountAndRollsBackPostgres(t *testing.T) {
	db := recoveryFixture(t)
	r := &userRepository{sql: db}
	ctx := t.Context()
	id := uuid.NewString()
	ok, err := r.ReserveDurableBalance(ctx, 42, id, "retry", decimal.RequireFromString("0.35"), decimal.Zero, false)
	require.NoError(t, err)
	require.True(t, ok)
	require.NoError(t, r.saveReleaseProof(ctx, 42, []string{id}, "all_rejected", service.HoldProofKeys{APIKeyID: 777, Attempts: []service.HoldProofAttempt{{AccountID: 55, RequestID: "retry-1"}}}))
	_, err = db.Exec(`ALTER TABLE billing_balance_reservation_totals ADD CONSTRAINT injected_failure CHECK(reserved_usd>0)`)
	require.NoError(t, err)
	require.Error(t, r.RecoverBalanceHolds(ctx))
	assertProtectedBalanceState(t, db, "1", "0.35", 1, 0)
	_, err = db.Exec(`ALTER TABLE billing_balance_reservation_totals DROP CONSTRAINT injected_failure; UPDATE billing_balance_release_proofs SET amount_usd=0.34,next_check_at=now()`)
	require.NoError(t, err)
	require.NoError(t, r.RecoverBalanceHolds(ctx))
	assertProtectedBalanceState(t, db, "1", "0.35", 1, 0)
	var pending int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM billing_balance_release_proofs WHERE completed_at IS NULL`).Scan(&pending))
	require.Equal(t, 1, pending)
	_, err = db.Exec(`UPDATE billing_balance_release_proofs SET amount_usd=0.35,next_check_at=now()`)
	require.NoError(t, err)
	require.NoError(t, r.RecoverBalanceHolds(ctx))
	assertProtectedBalanceState(t, db, "1", "0", 0, 0)
}
