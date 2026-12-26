package repository

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func durableReservationTestDB(t testing.TB) *sql.DB {
	t.Helper()
	db := monitoringFinancialTestDB(t)
	db.SetMaxOpenConns(8)
	for _, name := range []string{"310_billing_balance_reservations.sql", "314_billing_balance_release_wallet_round_trip.sql", "326_balance_hold_identity.sql"} {
		raw, err := migrations.FS.ReadFile(name)
		require.NoError(t, err)
		_, err = db.Exec(string(raw))
		require.NoError(t, err)
	}
	_, err := db.Exec(`INSERT INTO users (id, balance) VALUES (42,1),(43,1)`)
	require.NoError(t, err)
	return db
}

func newProtectedBalanceService(t *testing.T, db *sql.DB, mr *miniredis.Miniredis) *service.BillingCacheService {
	t.Helper()
	var cache service.BillingCache
	if mr != nil {
		rdb := redis.NewClient(&redis.Options{Addr: mr.Addr(), MaxRetries: -1})
		t.Cleanup(func() { _ = rdb.Close() })
		cache = &billingCache{rdb: rdb}
	}
	cfg := &config.Config{}
	cfg.Database.MaxOpenConns = 16
	cfg.Billing.InflightReservation = config.InflightReservationConfig{
		Enabled: true, EnforceBalanceLimitOnFirstReservation: true, AggregateCounterEnabled: true, TTLSeconds: 1,
	}
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	svc := service.NewBillingCacheService(cache, NewUserRepository(client, db), nil, nil, nil, nil, cfg, nil)
	t.Cleanup(svc.Stop)
	return svc
}

// This reproduces the original fail-open on an empty Redis even though an
// accepted request on another gateway is still live.
func TestProtectedBalanceAdmissionSurvivesRedisLoss(t *testing.T) {
	ctx := context.Background()
	db := durableReservationTestDB(t)
	mr := miniredis.RunT(t)
	a, b := newProtectedBalanceService(t, db, mr), newProtectedBalanceService(t, db, mr)
	user := &service.User{ID: 42}
	_, err := a.ReserveInflight(ctx, user, nil, nil, 1.01)
	require.ErrorIs(t, err, service.ErrInsufficientBalance)
	first, err := a.ReserveInflight(ctx, user, nil, nil, .8)
	require.NoError(t, err)
	defer first.HandlerDone()
	_, err = b.ReserveInflight(ctx, user, nil, nil, .8)
	require.ErrorIs(t, err, service.ErrInsufficientBalance)
	mr.FlushAll()
	_, err = b.ReserveInflight(ctx, user, nil, nil, .8)
	require.ErrorIs(t, err, service.ErrInsufficientBalance, "an empty Redis cannot make an accepted hold disappear")
	mr.Close()
	other, err := b.ReserveInflight(ctx, &service.User{ID: 43}, nil, nil, .8)
	require.NoError(t, err, "the affected balance must not block other users")
	other.HandlerDone()
	first.HandlerDone() // no dispatch: deterministic cleanup
	admitted, err := b.ReserveInflight(ctx, user, nil, nil, .8)
	require.NoError(t, err)
	admitted.HandlerDone()
}

func TestProtectedBalanceAdmissionKeepsUnknownAfterAbandonedTaskAndRestart(t *testing.T) {
	db := durableReservationTestDB(t)
	user := &service.User{ID: 42}
	a := newProtectedBalanceService(t, db, nil)
	ctx, cancel := context.WithCancel(context.Background())
	hold, err := a.ReserveInflight(ctx, user, nil, nil, .8)
	require.NoError(t, err)
	service.MarkInflightBalanceDispatched(service.WithInflightReservation(ctx, hold))
	abandon := hold.Acquire()
	cancel()
	hold.HandlerDone()
	abandon() // pool drop/panic/timeout; no durable settlement evidence
	a.Stop()
	// Move DB creation time back to prove that neither Redis TTL nor age can
	// authorize release; a new gateway has no in-memory reference at all.
	_, err = db.Exec(`UPDATE billing_balance_reservations SET created_at = now() - INTERVAL '2 days'`)
	require.NoError(t, err)
	b := newProtectedBalanceService(t, db, nil)
	_, err = b.ReserveInflight(context.Background(), user, nil, nil, .8)
	require.ErrorIs(t, err, service.ErrInsufficientBalance)
}

func TestProtectedBalanceAdmissionIsolatesLockedUser(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	db := durableReservationTestDB(t)
	blocker, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = blocker.Rollback() }()
	_, err = blocker.ExecContext(ctx, `SELECT pg_advisory_xact_lock(`+billingBalanceHoldLock+`)`, 42)
	require.NoError(t, err)
	ok, err := (&userRepository{sql: db}).ReserveDurableBalance(ctx, 42, uuid.NewString(), "blocked-wallet", decimal.NewFromFloat(.8), decimal.Zero, false)
	require.False(t, ok)
	require.ErrorIs(t, err, service.ErrDurableBalanceWalletLockBusy)
	require.NotErrorIs(t, err, service.ErrDurableBalanceSettlementBacklog)
	svc := newProtectedBalanceService(t, db, nil)
	_, err = svc.ReserveInflight(ctx, &service.User{ID: 42}, nil, nil, .8)
	require.ErrorIs(t, err, service.ErrBillingAdmissionBusy)
	other, err := svc.ReserveInflight(ctx, &service.User{ID: 43}, nil, nil, .8)
	require.NoError(t, err)
	other.HandlerDone()
}

func TestProtectedBalanceSingleRefusesNonFiniteWalletState(t *testing.T) {
	for _, injection := range []struct{ name, statement string }{
		{"balance", `UPDATE users SET balance='NaN'::numeric WHERE id=42`},
		{"hold_total", `INSERT INTO billing_balance_reservation_totals(user_id,reserved_usd) VALUES (42,'NaN'::numeric)`},
	} {
		t.Run(injection.name, func(t *testing.T) {
			db := durableReservationTestDB(t)
			_, err := db.Exec(injection.statement)
			require.NoError(t, err)
			svc := newProtectedBalanceService(t, db, nil)
			ctx := context.Background()
			hold, err := svc.ReserveInflight(ctx, &service.User{ID: 42}, nil, nil, .1)
			require.Nil(t, hold, "invalid money cannot be used to start a request")
			require.ErrorIs(t, err, service.ErrBillingServiceUnavailable)
			var n int
			require.NoError(t, db.QueryRow(`SELECT count(*) FROM billing_balance_reservations WHERE user_id=42`).Scan(&n))
			require.Zero(t, n)
			peer, err := svc.ReserveInflight(ctx, &service.User{ID: 43}, nil, nil, .1)
			require.NoError(t, err)
			peer.HandlerDone()
		})
	}
}

func reserveForSettlement(t *testing.T, db *sql.DB, s *service.BillingCacheService, request string, estimate float64) (*service.InflightReservation, string) {
	t.Helper()
	ctx := context.WithValue(context.Background(), ctxkey.RequestID, request)
	hold, err := s.ReserveInflight(ctx, &service.User{ID: 42}, nil, nil, estimate)
	require.NoError(t, err)
	service.MarkInflightBalanceDispatched(service.WithInflightReservation(ctx, hold))
	t.Cleanup(hold.HandlerDone)
	var id string
	require.NoError(t, db.QueryRow(`SELECT reservation_id FROM billing_balance_reservations WHERE gateway_request_id = $1`, request).Scan(&id))
	return hold, id
}

func assertProtectedBalanceState(t *testing.T, db *sql.DB, amount, total string, holds, claims int) {
	t.Helper()
	var balance, reserved, detail decimal.Decimal
	var n, dedup int
	require.NoError(t, db.QueryRow(`SELECT balance FROM users WHERE id = 42`).Scan(&balance))
	require.NoError(t, db.QueryRow(`SELECT reserved_usd FROM billing_balance_reservation_totals WHERE user_id = 42`).Scan(&reserved))
	require.NoError(t, db.QueryRow(`SELECT coalesce(sum(amount_usd),0), count(*) FROM billing_balance_reservations WHERE user_id = 42`).Scan(&detail, &n))
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM usage_billing_dedup`).Scan(&dedup))
	require.Equal(t, amount, balance.String())
	require.Equal(t, total, reserved.String())
	require.True(t, reserved.Equal(detail))
	require.Equal(t, holds, n)
	require.Equal(t, claims, dedup)
}

func TestProtectedBalanceReservationSettlementIsAtomicAndDeduplicated(t *testing.T) {
	ctx := context.Background()
	db := durableReservationTestDB(t)
	s := newProtectedBalanceService(t, db, nil)
	prior, id := reserveForSettlement(t, db, s, "gateway-request", .8)
	prior.HandlerDone() // handler ended; the bill has not been persisted
	assertProtectedBalanceState(t, db, "1", "0.8", 1, 0)
	repo := &usageBillingRepository{db: db}
	// Induce a failure in release after the monetary UPDATE. The bill and
	// dedup claim must roll back too, not leave an inconsistent budget view.
	_, err := db.Exec(`ALTER TABLE billing_balance_reservation_totals ADD CONSTRAINT test_release_guard CHECK (reserved_usd > 0)`)
	require.NoError(t, err)
	cmd := &service.UsageBillingCommand{UserID: 42, APIKeyID: 15, RequestID: "upstream-bill", BalanceCost: .6, BalanceReservationID: id}
	_, err = repo.Apply(ctx, cmd)
	require.Error(t, err)
	assertProtectedBalanceState(t, db, "1", "0.8", 1, 0)
	_, err = db.Exec(`ALTER TABLE billing_balance_reservation_totals DROP CONSTRAINT test_release_guard`)
	require.NoError(t, err)
	result, err := repo.Apply(ctx, cmd)
	require.NoError(t, err)
	require.True(t, result.Applied)
	assertProtectedBalanceState(t, db, "0.4", "0", 0, 1)
	_, err = s.ReserveInflight(ctx, &service.User{ID: 42}, nil, nil, .40000001)
	require.ErrorIs(t, err, service.ErrInsufficientBalance)
	_, newHoldID := reserveForSettlement(t, db, s, "gateway-retry", .3)
	cmd.BalanceReservationID = newHoldID
	result, err = repo.Apply(ctx, cmd)
	require.NoError(t, err)
	require.False(t, result.Applied)
	assertProtectedBalanceState(t, db, "0.4", "0", 0, 1)
}

func TestProtectedBalanceReservationArchivedDuplicateDoesNotRecreateClaim(t *testing.T) {
	ctx := context.Background()
	db := durableReservationTestDB(t)
	s := newProtectedBalanceService(t, db, nil)
	_, id := reserveForSettlement(t, db, s, "gw-archived", .8)
	_, err := db.Exec(`INSERT INTO usage_billing_dedup_archive(request_id,api_key_id,request_fingerprint) VALUES ('archived',15,'identical')`)
	require.NoError(t, err)
	repo := &usageBillingRepository{db: db}
	res, err := repo.Apply(ctx, &service.UsageBillingCommand{UserID: 42, APIKeyID: 15, RequestID: "archived", RequestFingerprint: "identical", BalanceCost: .6, BalanceReservationID: id})
	require.NoError(t, err)
	require.False(t, res.Applied)
	assertProtectedBalanceState(t, db, "1", "0", 0, 0)
	var archived int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM usage_billing_dedup_archive`).Scan(&archived))
	require.Equal(t, 1, archived)
}

func TestProtectedBalanceReservationBatchOnlyReleasesProvenHolds(t *testing.T) {
	ctx := context.Background()
	db := durableReservationTestDB(t)
	s := newProtectedBalanceService(t, db, nil)
	repo := &usageBillingRepository{db: db}
	_, err := db.Exec(`INSERT INTO usage_billing_dedup(request_id,api_key_id,request_fingerprint) VALUES ('conflict',15,'existing');
INSERT INTO usage_billing_dedup_archive(request_id,api_key_id,request_fingerprint) VALUES ('archived',15,'identical')`)
	require.NoError(t, err)
	_, conflict := reserveForSettlement(t, db, s, "gw-conflict", .3)
	_, archived := reserveForSettlement(t, db, s, "gw-archived", .3)
	_, settled := reserveForSettlement(t, db, s, "gw-settled", .3)
	outcomes, err := repo.ApplyBatch(ctx, []*service.UsageBillingCommand{
		{UserID: 42, APIKeyID: 15, RequestID: "conflict", RequestFingerprint: "new", BalanceCost: .2, BalanceReservationID: conflict},
		{UserID: 42, APIKeyID: 15, RequestID: "archived", RequestFingerprint: "identical", BalanceCost: .2, BalanceReservationID: archived},
		{UserID: 42, APIKeyID: 15, RequestID: "new", BalanceCost: .2, BalanceReservationID: settled},
	})
	require.NoError(t, err)
	require.ErrorIs(t, outcomes[0].Err, service.ErrUsageBillingRequestConflict)
	require.False(t, outcomes[1].Result.Applied)
	require.True(t, outcomes[2].Result.Applied)
	assertProtectedBalanceState(t, db, "0.8", "0.3", 1, 2)
}

func TestProtectedBalanceReservationResizesGeminiHoldWithoutDroppingIt(t *testing.T) {
	ctx := context.Background()
	db := durableReservationTestDB(t)
	s := newProtectedBalanceService(t, db, nil)
	prior, _ := reserveForSettlement(t, db, s, "gemini-create", .7)
	ctx = service.WithInflightReservation(ctx, prior)
	user := &service.User{ID: 42}
	newHold, err := s.ReserveFixedCharge(ctx, user, nil, nil, nil, 1.1)
	require.ErrorIs(t, err, service.ErrInsufficientBalance)
	require.Nil(t, newHold)
	assertProtectedBalanceState(t, db, "1", "0.7", 1, 0)
	newHold, err = s.ReserveFixedCharge(ctx, user, nil, nil, nil, .9)
	require.NoError(t, err)
	require.Same(t, prior, newHold)
	assertProtectedBalanceState(t, db, "1", "0.9", 1, 0)
}

func TestProtectedBalanceReservationDeferredVideoSettlesByUserKeyAndJob(t *testing.T) {
	ctx := context.Background()
	db := durableReservationTestDB(t)
	s := newProtectedBalanceService(t, db, nil)
	prior, _ := reserveForSettlement(t, db, s, "video-create", .8)
	require.NoError(t, service.BindDeferredVideoReservation(service.WithInflightReservation(ctx, prior), 15, "job-a"))
	require.Error(t, service.BindDeferredVideoReservation(service.WithInflightReservation(ctx, prior), 15, "job-b"))
	prior.HandlerDone()
	repo := &usageBillingRepository{db: db}
	_, err := repo.Apply(ctx, &service.UsageBillingCommand{UserID: 43, APIKeyID: 15, RequestID: "grok-video:job-b", BalanceCost: .1, DeferredVideoSettlement: true})
	require.NoError(t, err)
	assertProtectedBalanceState(t, db, "1", "0.8", 1, 1)
	cmd := &service.UsageBillingCommand{UserID: 42, APIKeyID: 15, RequestID: service.StableGrokVideoBillingRequestID("job-a"), BalanceCost: .6, DeferredVideoSettlement: true}
	result, err := repo.Apply(ctx, cmd)
	require.NoError(t, err)
	require.True(t, result.Applied)
	assertProtectedBalanceState(t, db, "0.4", "0", 0, 2)
}

// This is a 60,000-hold SQL state check, not 60,000 live gateway requests.
func TestProtectedBalanceReservationWithSixtyThousandPersistedHolds(t *testing.T) {
	ctx := context.Background()
	db := durableReservationTestDB(t)
	_, err := db.Exec(`INSERT INTO billing_balance_reservation_totals VALUES (42,0.6);
INSERT INTO billing_balance_reservations(user_id,reservation_id,amount_usd)
SELECT 42,gen_random_uuid(),0.00001 FROM generate_series(1,60000)`)
	require.NoError(t, err)
	repo := &userRepository{sql: db}
	id := uuid.NewString()
	allowed, err := repo.ReserveDurableBalance(ctx, 42, id, "hot-user", decimal.RequireFromString("0.4"), decimal.Zero, false)
	require.NoError(t, err)
	require.True(t, allowed)
	allowed, err = repo.ReserveDurableBalance(ctx, 42, uuid.NewString(), "over-budget", decimal.RequireFromString("0.00000001"), decimal.Zero, false)
	require.NoError(t, err)
	require.False(t, allowed)
	require.NoError(t, repo.ReleaseDurableBalance(ctx, 42, id))
	assertProtectedBalanceState(t, db, "1", "0.6", 60000, 0)
}
