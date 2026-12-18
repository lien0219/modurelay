package repository

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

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
