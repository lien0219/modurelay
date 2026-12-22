package repository

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

// The dependency services must be disposable. HTTP/provider capacity and
// failover are separate acceptance checks, not implied by this test.
func TestAdaptiveAdmissionWithSharedPostgresRedis(t *testing.T) {
	addr := os.Getenv("MODURELAY_ADAPTIVE_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set MODURELAY_ADAPTIVE_TEST_REDIS_ADDR to an isolated real Redis")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	db := durableUsageTestDB(t)
	for _, name := range []string{"312_gateway_admission_budget.sql", "313_gateway_admission_cluster_profile.sql"} {
		ddl, err := migrations.FS.ReadFile(name)
		require.NoError(t, err)
		_, err = db.ExecContext(ctx, string(ddl))
		require.NoError(t, err)
	}
	cfg := &config.Config{Deployment: config.DeploymentConfig{Profile: config.DeploymentProfileCluster}}
	cfg.Database.MaxOpenConns = 16
	cfg.Redis.PoolSize = 16
	cfg.Gateway.ConcurrencySlotTTLMinutes = 1
	cfg.Gateway.Admission = config.GatewayAdmissionConfig{Enabled: true, SiteRegularLimit: 24, InstanceRegularLimit: 12,
		RegularUserInstanceLimit: 2, InstanceBurstLimit: 8, BurstUserInstanceLimit: 6, AdaptiveUserSlotBatchEnabled: true}
	cfg.Billing.InflightReservation = config.InflightReservationConfig{Enabled: true, EnforceBalanceLimitOnFirstReservation: true, AdaptiveBatchEnabled: true}

	type gateway struct {
		gate       *service.GatewayAdmission
		redisSlots *service.ConcurrencyService
		cache      service.ConcurrencyCache
		billing    *service.BillingCacheService
	}
	newGateway := func(label string) gateway {
		redisClient := redis.NewClient(&redis.Options{Addr: addr, DB: 15, MaxRetries: -1, PoolSize: 16})
		t.Cleanup(func() { require.NoError(t, redisClient.Close()) })
		require.NoError(t, redisClient.Ping(ctx).Err())
		gate, err := service.NewGatewayAdmission(ctx, cfg.Gateway.Admission, &gatewayAdmissionRepository{db: db, clusterProfile: true}, label)
		require.NoError(t, err)
		cache := ProvideConcurrencyCache(redisClient, cfg)
		redisSlots, err := service.ProvideConcurrencyService(cache, nil, cfg)
		require.NoError(t, err)
		t.Cleanup(redisSlots.Stop)
		billing := service.NewBillingCacheService(nil, &userRepository{sql: db}, nil, nil, nil, nil, cfg, nil)
		t.Cleanup(billing.Stop)
		return gateway{gate: gate, redisSlots: redisSlots, cache: cache, billing: billing}
	}
	a, b := newGateway("adaptive-a"), newGateway("adaptive-b")
	var finishes []func()
	var events []service.DurableUsageEvent
	admit := func(g gateway, userID int64, userLimit int) {
		done, err := g.gate.Acquire(userID, userLimit)
		require.NoError(t, err)
		finishes = append(finishes, done)
		r, err := g.redisSlots.AcquireUserSlot(ctx, userID, userLimit)
		require.NoError(t, err)
		require.True(t, r.Acquired)
		finishes = append(finishes, r.ReleaseFunc)
		id := fmt.Sprintf("adaptive-%d", len(events))
		requestCtx := context.WithValue(ctx, ctxkey.RequestID, id)
		hold, err := g.billing.ReserveInflight(requestCtx, &service.User{ID: userID}, nil, nil, .125)
		require.NoError(t, err)
		service.MarkInflightBalanceDispatched(service.WithInflightReservation(requestCtx, hold))
		finishes = append(finishes, hold.HandlerDone)
		var holdID string
		require.NoError(t, db.QueryRowContext(ctx, `SELECT reservation_id FROM billing_balance_reservations WHERE user_id=$1 AND gateway_request_id=$2`, userID, id).Scan(&holdID))
		cost := .0625
		command := service.UsageBillingCommand{RequestID: id, UserID: userID, APIKeyID: userID, AccountID: 60,
			Model: "fixture-model", InputTokens: 10, OutputTokens: 4, BalanceCost: cost, BalanceReservationID: holdID, ExpectedUsageCost: &cost}
		command.Normalize()
		events = append(events, service.DurableUsageEvent{Version: service.DurableUsageEventVersion, Command: command,
			Usage: service.UsageLog{RequestID: id, UserID: userID, APIKeyID: userID, AccountID: 60, Model: command.Model,
				InputTokens: 10, OutputTokens: 4, ActualCost: cost, TotalCost: cost, CreatedAt: time.Now()}})
	}
	t.Cleanup(func() {
		for _, finish := range finishes {
			finish()
		}
	})
	for range 3 {
		admit(a, 42, 6)
		admit(b, 42, 6)
	}
	blocked, err := b.redisSlots.AcquireUserSlot(ctx, 42, 6)
	require.NoError(t, err)
	require.False(t, blocked.Acquired, "the same user cannot use six slots per instance")
	_, err = b.billing.ReserveInflight(ctx, &service.User{ID: 42}, nil, nil, .251)
	require.ErrorIs(t, err, service.ErrInsufficientBalance, "both gateway instances count the same pending money")
	admit(b, 43, 2)
	require.EqualValues(t, 3, b.gate.Snapshot().BurstActive)
	require.EqualValues(t, 1, b.gate.Snapshot().RegularActive)
	assertProtectedBalanceState(t, db, "1", "0.75", 6, 0)

	producer := &usageBillingRepository{db: db}
	results, err := producer.EnqueueDurableUsageBatch(ctx, events)
	require.NoError(t, err)
	require.Len(t, results, len(events))
	for _, err := range results {
		require.NoError(t, err)
	}
	for _, finish := range finishes {
		finish()
	}
	finishes = nil
	require.NoError(t, a.gate.Close(ctx))
	require.NoError(t, b.gate.Close(ctx))
	a.billing.Stop() // journal remains available after admitting process stops
	consumer := &usageBillingRepository{db: db}
	for _, want := range []int{6, 1} {
		settled, err := consumer.SettleDurableUsageBatch(ctx, 32)
		require.NoError(t, err)
		require.Equal(t, want, settled.Processed)
		require.Zero(t, settled.Quarantined)
	}
	var usage int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT count(*) FROM usage_logs`).Scan(&usage))
	require.Equal(t, 7, usage)
	for _, userID := range []int64{42, 43} {
		left, err := b.cache.GetUserConcurrency(ctx, userID)
		require.NoError(t, err)
		require.Zero(t, left)
	}
	assertProtectedBalanceState(t, db, "0.625", "0", 0, 7)
	var balance string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT balance::numeric(20,4) FROM users WHERE id=43`).Scan(&balance))
	require.Equal(t, "0.9375", balance)
	settled, err := consumer.SettleDurableUsageBatch(ctx, 32)
	require.NoError(t, err)
	require.Zero(t, settled.Processed)
}

// Delay just the first authoritative read on an isolated PostgreSQL. This
// exercises real Redis grants, PostgreSQL holds and settlement, not HTTP/SSE.
type jitterBalanceRepo struct {
	*userRepository
	delayed *atomic.Bool
}

func (r *jitterBalanceRepo) GetBalance(ctx context.Context, id int64) (float64, error) {
	if r.delayed.CompareAndSwap(false, true) {
		if _, err := r.sql.ExecContext(ctx, "SELECT pg_sleep(0.18)"); err != nil {
			return 0, err
		}
	}
	return r.userRepository.GetBalance(ctx, id)
}

// Bind the real isolated writer through the production lookup, adding the
// same one-shot delay as in the shared-pool test.
func (r *jitterBalanceRepo) BalanceAdmissionRepository() service.UserRepository {
	dedicated, ok := r.userRepository.BalanceAdmissionRepository().(*userRepository)
	if !ok {
		return nil
	}
	return &jitterBalanceRepo{userRepository: dedicated, delayed: r.delayed}
}

func TestAdaptiveJitter500PostgresRedis(t *testing.T) {
	testAdaptivePostgresRedis(t, 500, false)
}

func TestElasticAdmissionPostgresRedis(t *testing.T) {
	testAdaptivePostgresRedis(t, 1000, true)
}

// Explicit opt-in only. These larger one-wallet trials are not CI timing gates.
func TestElasticCapacityLadderPostgresRedis(t *testing.T) {
	if os.Getenv("MODURELAY_RUN_CAPACITY_LADDER") != "1" {
		t.Skip("isolated capacity ladder not requested")
	}
	require.NotEmpty(t, os.Getenv("MODURELAY_ADAPTIVE_TEST_REDIS_ADDR"), "explicit ladder needs a disposable Redis")
	require.NotEmpty(t, os.Getenv("MODURELAY_MONITORING_TEST_DSN"), "explicit ladder needs a disposable PostgreSQL")
	for _, n := range []int{5000, 10000, 60000} {
		t.Run(strconv.Itoa(n), func(t *testing.T) { testAdaptivePostgresRedis(t, n, true) })
	}
}

func testAdaptivePostgresRedis(t *testing.T, total int, isolated bool) {
	addr := os.Getenv("MODURELAY_ADAPTIVE_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set MODURELAY_ADAPTIVE_TEST_REDIS_ADDR to an isolated real Redis")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 180*time.Second)
	defer cancel()
	db := durableUsageTestDB(t)
	cfg := &config.Config{Deployment: config.DeploymentConfig{Profile: config.DeploymentProfileCluster}}
	cfg.Database.MaxOpenConns = 64
	cfg.Billing.DurableUsageSettlement = config.DurableUsageSettlementConfig{Enabled: true, PoolMaxOpenConns: 8}

	cfg.Redis.PoolSize = 64
	cfg.Gateway.ConcurrencySlotTTLMinutes = 5
	cfg.Gateway.Admission = config.GatewayAdmissionConfig{Enabled: true, AdaptiveUserSlotBatchEnabled: true}
	cfg.Billing.InflightReservation = config.InflightReservationConfig{Enabled: true, AdaptiveBatchEnabled: true, EnforceBalanceLimitOnFirstReservation: true}
	for _, name := range []string{"312_gateway_admission_budget.sql", "313_gateway_admission_cluster_profile.sql"} {
		ddl, err := migrations.FS.ReadFile(name)
		require.NoError(t, err)
		_, err = db.ExecContext(ctx, string(ddl))
		require.NoError(t, err)
	}
	primary := db
	cfg.Gateway.RequestBodyMemoryBudgetBytes = 1 << 30
	cfg.Gateway.Admission.SiteRegularLimit = 168000
	cfg.Gateway.Admission.InstanceRegularLimit = 4800
	cfg.Gateway.Admission.RegularUserInstanceLimit = 1000
	cfg.Gateway.Admission.InstanceBurstLimit = 2400
	cfg.Gateway.Admission.BurstUserInstanceLimit = 2200
	walletBalance, remaining := "1", "0.5"
	reserve := 1 / float64(total)
	replicas, wave := 1, total
	if total == 60000 {
		// A 60k *overlap* is not a 60k arrival burst. Two sets of
		// gateway workers run concurrently against one real wallet at a time.
		// Keep all earlier grants and holds live until the final wave.
		replicas, wave = 30, 4000
		walletBalance, remaining, reserve = "6", "3", .0001
		_, err := db.ExecContext(ctx, "UPDATE users SET balance=6 WHERE id=42")
		require.NoError(t, err)
	} else if total > 2200 {
		// 24k configured grants need at least 24k dispatch planning units.
		cfg.Gateway.RequestBodyMemoryBudgetBytes = 2 << 30
		cfg.Gateway.Admission.InstanceRegularLimit = 24000
		cfg.Gateway.Admission.InstanceBurstLimit = 12000
		cfg.Gateway.Admission.BurstUserInstanceLimit = 10000
		cfg.Gateway.Admission.DispatchQueueWaitMS = 1000
		cfg.Billing.InflightReservation.AdmissionQueueBudgetMS = 2000
	}
	if isolated {
		// Saturate the business pool for the whole trial. The disposable
		// scoped writer is the only pool allowed to touch the money fixture.
		business, err := sql.Open("postgres", os.Getenv("MODURELAY_MONITORING_TEST_DSN"))
		require.NoError(t, err)
		defer func() { require.NoError(t, business.Close()) }()
		business.SetMaxOpenConns(1)
		held, err := business.Conn(ctx)
		require.NoError(t, err)
		defer func() { require.NoError(t, held.Close()) }()
		primary = business
		cfg.Billing.InflightReservation.AdmissionPoolMaxOpenConns = 8
		db.SetMaxOpenConns(8)
		db.SetMaxIdleConns(8)
		admissionPools.Store(primary, db)
		defer admissionPools.Delete(primary)
	} else {
		db.SetMaxOpenConns(cfg.PrimaryBusinessMaxOpenConns())
		db.SetMaxIdleConns(48)
	}
	users := &jitterBalanceRepo{userRepository: newUserRepositoryWithSQL(dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, primary))), primary), delayed: new(atomic.Bool)}
	client := redis.NewClient(&redis.Options{Addr: addr, DB: 15, MaxRetries: -1, PoolSize: 64})
	defer func() { require.NoError(t, client.Close()) }()
	require.NoError(t, client.Ping(ctx).Err())
	cache := ProvideConcurrencyCache(client, cfg)
	type gateway struct {
		gate    *service.GatewayAdmission
		slots   *service.ConcurrencyService
		billing *service.BillingCacheService
	}
	gateways := make([]gateway, replicas)
	for i := range gateways {
		g := &gateways[i]
		gate, err := service.NewGatewayAdmission(ctx, cfg.Gateway.Admission, &gatewayAdmissionRepository{db: db, clusterProfile: true}, fmt.Sprintf("jitter-%d", i))
		require.NoError(t, err)
		g.gate = gate
		defer func() { require.NoError(t, gate.Close(ctx)) }()
		g.slots, err = service.ProvideConcurrencyService(cache, nil, cfg)
		require.NoError(t, err)
		defer g.slots.Stop()
		g.billing = service.NewBillingCacheService(nil, users, nil, nil, nil, nil, cfg, nil)
		defer g.billing.Stop()
	}
	key := &service.APIKey{User: &service.User{ID: 42, Concurrency: total}}
	type result struct {
		phase  string
		finish func()
		slot   *service.AcquireResult
		hold   *service.InflightReservation
		err    error
	}
	results := make([]result, total)
	var group sync.WaitGroup
	obs := new(service.OpsService)
	obs.SetMetricsCollector(new(service.OpsMetricsCollector))
	before := obs.InstancePoolCounters()
	begin := time.Now()
	for startIndex := 0; startIndex < total; startIndex += wave {
		start := make(chan struct{})
		for i := startIndex; i < startIndex+wave; i++ {
			group.Go(func() {
				<-start
				r := &results[i]
				g := gateways[i/(total/replicas)]
				r.phase = "gateway"
				r.finish, r.err = g.gate.Acquire(42, total)
				if r.err != nil {
					return
				}
				request, _ := g.billing.WithAdaptiveAdmissionQueueBudget(context.WithValue(ctx, ctxkey.RequestID, fmt.Sprintf("jitter-%d", i)), key)
				defer service.ReleaseAdaptiveAdmissionCredit(request)
				r.phase = "slot"
				r.slot, r.err = g.slots.AcquireUserSlot(request, 42, total)
				if r.err != nil || !r.slot.Acquired {
					return
				}
				r.phase = "eligibility"
				if r.err = g.billing.CheckBillingEligibility(request, key.User, key, nil, nil, ""); r.err != nil {
					return
				}
				r.phase = "hold"
				r.hold, r.err = g.billing.ReserveInflight(request, key.User, nil, nil, reserve)
			})
		}
		close(start)
		group.Wait()
	}
	failures := map[string]int{}
	for _, r := range results {
		if r.err != nil || r.hold == nil {
			failures[fmt.Sprintf("%s: %v", r.phase, r.err)]++
		}
	}
	t.Logf("%d same-wallet attempts; admission elapsed=%s; isolated=%t; failures=%v", total, time.Since(begin), isolated, failures)
	after := obs.InstancePoolCounters()
	for k, v := range after {
		if v != before[k] && (strings.Contains(k, "busy") || strings.Contains(k, "queue_") || strings.Contains(k, "wallet_retry") || strings.Contains(k, "handoff_")) {
			t.Logf("admission metric %s delta=%.0f", k, v-before[k])
		}
	}
	defer func() {
		for _, r := range results {
			if r.finish != nil {
				r.finish()
			}
			if r.slot != nil && r.slot.Acquired {
				group.Go(r.slot.ReleaseFunc)
			}
			if r.hold != nil {
				group.Go(r.hold.HandlerDone)
			}
		}
		group.Wait()
	}()
	require.True(t, users.delayed.Load())
	for _, r := range results {
		require.NoError(t, r.err)
		require.True(t, r.slot.Acquired)
		require.NotNil(t, r.hold)
	}
	active, err := cache.GetUserConcurrency(ctx, 42)
	require.NoError(t, err)
	require.Equal(t, total, active)
	assertProtectedBalanceState(t, db, walletBalance, walletBalance, total, 0)
	extra, err := gateways[0].slots.AcquireUserSlot(ctx, 42, total)
	require.NoError(t, err)
	require.False(t, extra.Acquired)
	_, err = gateways[0].billing.ReserveInflight(ctx, key.User, nil, nil, .001)
	require.ErrorIs(t, err, service.ErrInsufficientBalance)
	rows, err := db.QueryContext(ctx, "SELECT gateway_request_id, reservation_id FROM billing_balance_reservations WHERE user_id=42")
	require.NoError(t, err)
	defer func() { require.NoError(t, rows.Close()) }()
	var events []service.DurableUsageEvent
	for rows.Next() {
		var id, holdID string
		require.NoError(t, rows.Scan(&id, &holdID))
		cost := reserve / 2
		cmd := service.UsageBillingCommand{
			RequestID: id, UserID: 42, APIKeyID: 42, AccountID: 60,
			Model: "fixture-model", InputTokens: 10, OutputTokens: 4,
			BalanceCost: cost, BalanceReservationID: holdID, ExpectedUsageCost: &cost,
		}
		cmd.Normalize()
		events = append(events, service.DurableUsageEvent{
			Version: service.DurableUsageEventVersion, Command: cmd,
			Usage: service.UsageLog{
				RequestID: id, UserID: 42, APIKeyID: 42, AccountID: 60, Model: cmd.Model,
				InputTokens: 10, OutputTokens: 4, ActualCost: cost, TotalCost: cost, CreatedAt: time.Now(),
			},
		})
	}
	require.NoError(t, rows.Err())
	require.Len(t, events, total)
	for i, r := range results {
		service.MarkInflightBalanceDispatched(service.WithInflightReservation(ctx, r.hold))
		r.hold.HandlerDone()
		group.Go(r.slot.ReleaseFunc)
		results[i].slot = nil
		results[i].hold = nil
	}
	group.Wait()
	active, err = cache.GetUserConcurrency(ctx, 42)
	require.NoError(t, err)
	require.Zero(t, active)
	journal := &usageBillingRepository{db: db}
	for chunk := range slices.Chunk(events, 64) {
		outcomes, err := journal.EnqueueDurableUsageBatch(ctx, chunk)
		require.NoError(t, err)
		require.Len(t, outcomes, len(chunk))
		for _, outcome := range outcomes {
			require.NoError(t, outcome)
		}
	}
	require.NoError(t, journal.EnqueueDurableUsage(ctx, events[0]), "duplicate capture must not double debit")
	for left := total; left > 0; {
		done, err := journal.SettleDurableUsageBatch(ctx, 128)
		require.NoError(t, err)
		require.Positive(t, done.Processed)
		require.Zero(t, done.Quarantined)
		left -= done.Processed
	}
	done, err := journal.SettleDurableUsageBatch(ctx, 128)
	require.NoError(t, err)
	require.Zero(t, done.Processed)
	assertProtectedBalanceState(t, db, remaining, "0", 0, total)
	// Reconcile each generated request, not just aggregate spend. Neither
	// duplicates nor a missing request offset by an unrelated row can pass.
	var usage, matched, pending int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT
        (SELECT count(*) FROM usage_logs), count(*),
        (SELECT count(*) FROM billing_usage_settlement_jobs)
        FROM generate_series(0,$1::int-1) i
        JOIN usage_logs u ON u.request_id='jitter-'||i::text AND u.api_key_id=42 AND u.user_id=42
        JOIN usage_billing_dedup d USING(request_id,api_key_id)
        WHERE u.actual_cost=$2::numeric AND d.expected_usage_cost=$2::numeric`, total, reserve/2).Scan(&usage, &matched, &pending))
	require.Equal(t, total, usage)
	require.Equal(t, total, matched)
	require.Zero(t, pending)
	if isolated {
		require.Zero(t, primary.Stats().WaitCount, "a saturated business pool must not see admission traffic")
	}
}
