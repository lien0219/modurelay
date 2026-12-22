package service

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func jitterAdmissionConfig() *config.Config {
	cfg := &config.Config{Deployment: config.DeploymentConfig{Profile: config.DeploymentProfileCluster}}
	cfg.Database.MaxOpenConns = 64
	cfg.Redis.PoolSize = 64
	cfg.Gateway.Admission.Enabled = true
	cfg.Gateway.Admission.AdaptiveUserSlotBatchEnabled = true
	cfg.Billing.DurableUsageSettlement.Enabled = true
	cfg.Billing.DurableUsageSettlement.PoolMaxOpenConns = 8
	cfg.Billing.InflightReservation = config.InflightReservationConfig{Enabled: true, EnforceBalanceLimitOnFirstReservation: true, AdaptiveBatchEnabled: true}
	return cfg
}

// Exercise the real dispatch, Redis batch, eligibility and durable hold queues.
// Only the stores and the clock are fake. All 500 user slots stay open until
// every hold has been acknowledged, just as for overlapping SSE handlers.
func TestAdaptiveJitterBurst500(t *testing.T) {
	for _, delay := range []time.Duration{100 * time.Millisecond, 200 * time.Millisecond, 300 * time.Millisecond} {
		t.Run(delay.String(), func(t *testing.T) {
			exerciseJitterBurst(t, jitterAdmissionConfig(), 500, delay)
		})
	}
}

func TestElasticDispatchBurst(t *testing.T) {
	for _, total := range []int{1000, 2200} {
		t.Run(fmt.Sprint(total), func(t *testing.T) {
			cfg := jitterAdmissionConfig()
			a := &cfg.Gateway.Admission
			a.SiteRegularLimit = 168000
			a.InstanceRegularLimit = 4800
			a.RegularUserInstanceLimit = 1000
			a.InstanceBurstLimit = 2400
			a.BurstUserInstanceLimit = 2200
			cfg.Gateway.RequestBodyMemoryBudgetBytes = 1 << 30
			exerciseJitterBurst(t, cfg, total, 180*time.Millisecond)
		})
	}
}

func exerciseJitterBurst(t *testing.T, cfg *config.Config, total int, delay time.Duration) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		const hot = 42
		firstRead := make(chan struct{})
		var slowRead, slowRedis, slowWrite atomic.Bool
		store := &reservedBalanceBatchStoreProbe{}
		store.getBalance = func(_ context.Context, id int64) (float64, error) {
			if id == hot && slowRead.CompareAndSwap(false, true) {
				close(firstRead)
				time.Sleep(delay)
			}
			return 1000, nil
		}
		// A worker can take the first hold before any peers enqueue, especially
		// on one CPU. Delay the first write, regardless of its batch size.
		store.beforeWrite = func() {
			if slowWrite.CompareAndSwap(false, true) {
				time.Sleep(75 * time.Millisecond)
			}
		}
		store.write = func(_ context.Context, items []DurableBalanceBatchItem) ([]DurableBalanceBatchDecision, error) {
			if len(items) > DurableAdaptiveBalanceBatchMaxItems {
				t.Errorf("oversized wallet transaction: %d", len(items))
			}
			return allowReservedBatch(items), nil
		}
		svc := NewBillingCacheService(nil, store, nil, nil, nil, nil, cfg, nil)
		defer svc.Stop()
		cache := &dispatchDecidingSlotStore{}
		var acquired, removed atomic.Int64
		cache.acquire = func(_ context.Context, _ int64, items []UserSlotBatchRequest) ([]bool, error) {
			if slowRedis.CompareAndSwap(false, true) {
				time.Sleep(50 * time.Millisecond)
			}
			acquired.Add(int64(len(items)))
			return confirmUserSlotBatch(items), nil
		}
		cache.release = func(_ context.Context, _ int64, ids []string) error { removed.Add(int64(len(ids))); return nil }
		concurrency, err := ProvideConcurrencyService(cache, nil, cfg)
		require.NoError(t, err)
		defer concurrency.Stop()
		slots := concurrency.adaptiveUserSlots
		key := &APIKey{User: &User{ID: hot, Concurrency: total}}
		type result struct {
			slot *AcquireResult
			hold *InflightReservation
			err  error
		}
		results := make(chan result, total)
		run := func(i int) {
			ctx, _ := svc.WithAdaptiveAdmissionQueueBudget(context.Background(), key)
			slot, err := slots.acquireWithDispatch(ctx, hot, UserSlotBatchRequest{RequestID: fmt.Sprint(i), Limit: total})
			if err == nil && (slot == nil || !slot.Acquired) {
				err = errors.New("slot denied")
			}
			if err == nil {
				err = svc.checkBalanceEligibility(ctx, hot)
			}
			var hold *InflightReservation
			if err == nil {
				hold, err = svc.ReserveInflight(ctx, key.User, nil, nil, .1)
			}
			ReleaseAdaptiveAdmissionCredit(ctx)
			results <- result{slot, hold, err}
		}
		go run(0)
		<-firstRead
		for i := 1; i < total; i++ {
			go run(i)
		}
		synctest.Wait()
		require.NoError(t, svc.checkBalanceEligibility(context.Background(), hot+1), "another wallet must keep moving")
		completions := make([]result, total)
		for i := range completions {
			completions[i] = <-results
		}
		requireDispatchDrained(t, svc.adaptiveBalanceBatch.dispatch)
		require.Zero(t, removed.Load())
		ids := map[string]bool{}
		var rejected int
		for _, r := range completions {
			if r.slot != nil && r.slot.Acquired {
				r.slot.ReleaseFunc()
			}
			if r.err != nil {
				rejected++
				continue
			}
			require.NotNil(t, r.hold)
			ids[r.hold.requestID] = true
			r.hold.HandlerDone()
		}
		require.Zero(t, rejected, "transient jitter must not discard eligible work")
		require.Len(t, ids, total)
		require.EqualValues(t, total, acquired.Load())
		require.Equal(t, acquired.Load(), removed.Load())
		require.True(t, slowWrite.Load(), "the first wallet write must experience jitter")
		require.Positive(t, store.batchWrites.Load(), "queued holds must still exercise the batch writer")
	})
}

func TestAdaptiveJitterWithdrawBeforeSlowReadFinishes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		started, proceed := make(chan struct{}), make(chan struct{})
		first := sync.OnceFunc(func() { close(started); <-proceed })
		unblock := sync.OnceFunc(func() { close(proceed) })
		var reads atomic.Int64
		store := &reservedBalanceBatchStoreProbe{getBalance: func(context.Context, int64) (float64, error) {
			reads.Add(1)
			first()
			return 1000, nil
		}}
		svc := NewBillingCacheService(nil, store, nil, nil, nil, nil, jitterAdmissionConfig(), nil)
		defer svc.Stop()
		defer unblock()
		q := svc.adaptiveBalanceBatch.queue
		const hot = 42
		results := make(chan error, 257)
		submit := func(ctx context.Context) { results <- svc.checkBalanceEligibility(ctx, hot) }
		go submit(context.Background())
		<-started
		parent, cancel := context.WithCancel(context.Background())
		defer cancel()
		for range 128 {
			go submit(parent)
			go submit(context.Background())
		}
		synctest.Wait()
		require.Equal(t, 256, batchPending(q))
		cancel()
		synctest.Wait()
		require.Equal(t, 128, batchPending(q), "cancellation must release pending credit before the next SQL turn")
		for range 128 {
			require.ErrorIs(t, <-results, ErrBillingServiceUnavailable)
		}
		time.Sleep(101 * time.Millisecond)
		synctest.Wait()
		require.Zero(t, batchPending(q), "the unshared read timeout must immediately free capacity")
		for range 128 {
			require.ErrorIs(t, <-results, ErrBillingAdmissionBusy)
		}
		for range 191 {
			go submit(context.Background())
		}
		synctest.Wait()
		require.Equal(t, 191, batchPending(q))
		unblock()
		for range 192 {
			require.NoError(t, <-results)
		}
		synctest.Wait()
		q.mu.Lock()
		users := len(q.tenants)
		q.mu.Unlock()
		require.Zero(t, users)
		require.EqualValues(t, 2, reads.Load(), "one fresh read for a full ready wallet, no stale result reuse")
	})
}

func TestAdaptiveJitterRedisTimeoutWithdrawsWithoutStarting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &dispatchDecidingSlotStore{}
		started, proceed := make(chan struct{}), make(chan struct{})
		first := sync.OnceFunc(func() { close(started); <-proceed })
		unblock := sync.OnceFunc(func() { close(proceed) })
		var calls atomic.Int64
		store.acquire = func(_ context.Context, _ int64, items []UserSlotBatchRequest) ([]bool, error) {
			calls.Add(int64(len(items)))
			first()
			return confirmUserSlotBatch(items), nil
		}
		slots := newAdaptiveUserSlotBatch(store, store, 64)
		defer slots.stop()
		defer unblock()
		cfg := jitterAdmissionConfig()
		cfg.Gateway.Admission.UserSlotQueueWaitMS = 320
		svc := NewBillingCacheService(nil, &reservedBalanceBatchStoreProbe{}, nil, nil, nil, nil, cfg, nil)
		defer svc.Stop()
		key := &APIKey{User: &User{ID: 42}}
		run := func(parent context.Context, id string, results chan error) {
			ctx, _ := svc.WithAdaptiveAdmissionQueueBudget(parent, key)
			_, err := slots.acquire(ctx, 42, UserSlotBatchRequest{RequestID: id, Limit: 500})
			results <- err
		}
		before := userSlotBatchCounters.queueWithdrawn.Load()
		results := make(chan error, 3)
		go run(context.Background(), "executing", results)
		<-started
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go run(ctx, "cancel", results)
		go run(context.Background(), "timeout", results)
		synctest.Wait()
		cancel()
		require.ErrorIs(t, <-results, context.Canceled)
		time.Sleep(310 * time.Millisecond)
		synctest.Wait()
		require.Equal(t, 1, batchPending(slots.acquires))
		time.Sleep(11 * time.Millisecond)
		require.ErrorIs(t, <-results, ErrUserSlotBatchBusy)
		require.Zero(t, batchPending(slots.acquires))
		require.EqualValues(t, 2, userSlotBatchCounters.queueWithdrawn.Load()-before)
		unblock()
		require.NoError(t, <-results)
		synctest.Wait()
		require.EqualValues(t, 1, calls.Load())
	})
}

func TestAdaptiveJitterHoldHonorsRemainingBudgetAndNeverWritesExpiredItem(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cfg := jitterAdmissionConfig()
		cfg.Billing.InflightReservation.AdmissionQueueBudgetMS = 400
		cfg.Billing.InflightReservation.HoldQueueWaitMS = 300
		store := &blockedAdaptiveHoldProbe{userID: 42, started: make(chan struct{}), proceed: make(chan struct{})}
		svc := NewBillingCacheService(nil, store, nil, nil, nil, nil, cfg, nil)
		defer svc.Stop()
		unblock := sync.OnceFunc(func() { close(store.proceed) })
		defer unblock()
		key := &APIKey{User: &User{ID: 42}}
		results := make(chan error, 4)
		reserve := func(prior time.Duration) {
			ctx, _ := svc.WithAdaptiveAdmissionQueueBudget(context.Background(), key)
			adaptiveAdmissionFrom(ctx).spent.Store(int64(prior))
			h, err := svc.ReserveInflight(ctx, key.User, nil, nil, .1)
			h.HandlerDone()
			results <- err
		}
		go reserve(0)
		<-store.started
		go reserve(0)
		go reserve(180 * time.Millisecond)
		go reserve(400 * time.Millisecond)
		synctest.Wait()
		require.ErrorIs(t, <-results, ErrBillingAdmissionBusy)
		q := svc.adaptiveBalanceBatch.queue
		time.Sleep(210 * time.Millisecond)
		synctest.Wait()
		require.Equal(t, 2, batchPending(q))
		time.Sleep(20 * time.Millisecond)
		require.ErrorIs(t, <-results, ErrBillingAdmissionBusy)
		require.Equal(t, 1, batchPending(q))
		time.Sleep(80 * time.Millisecond)
		require.ErrorIs(t, <-results, ErrBillingAdmissionBusy)
		require.Zero(t, batchPending(q))
		unblock()
		require.NoError(t, <-results)
		synctest.Wait()
		require.EqualValues(t, 1, store.regularHolds.Load())
		require.Zero(t, store.batchWrites.Load())
	})
}

func TestAdaptiveJitterBoundedOutageAndRecovery(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cfg := jitterAdmissionConfig()
		cfg.Billing.InflightReservation.EligibilityQueueWaitMS = 350
		started := make(chan struct{})
		var reads atomic.Int64
		store := &reservedBalanceBatchStoreProbe{getBalance: func(context.Context, int64) (float64, error) {
			if reads.Add(1) == 1 {
				close(started)
				time.Sleep(750 * time.Millisecond)
			}
			return 10, nil
		}}
		svc := NewBillingCacheService(nil, store, nil, nil, nil, nil, cfg, nil)
		defer svc.Stop()
		key := &APIKey{User: &User{ID: 42}}
		ctx, ok := svc.WithAdaptiveAdmissionQueueBudget(context.Background(), key)
		require.True(t, ok)
		subscription, _ := svc.WithAdaptiveAdmissionQueueBudget(context.Background(), &APIKey{User: key.User, Group: &Group{SubscriptionType: SubscriptionTypeSubscription}})
		require.Nil(t, adaptiveAdmissionFrom(subscription).gate)
		require.Equal(t, adaptiveDispatchQueueBudget, adaptiveAdmissionFrom(subscription).gate.queueWaits().Total)
		first := make(chan error, 1)
		go func() { first <- svc.checkBalanceEligibility(ctx, 42) }()
		<-started
		before := billingInflightCounters.batchQueues[0].withdrawn.Load()
		other, _ := svc.WithAdaptiveAdmissionQueueBudget(context.Background(), key)
		begin := time.Now()
		require.ErrorIs(t, svc.checkBalanceEligibility(other, 42), ErrBillingAdmissionBusy)
		require.Equal(t, 350*time.Millisecond, time.Since(begin))
		require.EqualValues(t, 1, billingInflightCounters.batchQueues[0].withdrawn.Load()-before)
		require.NoError(t, <-first)
		next, _ := svc.WithAdaptiveAdmissionQueueBudget(context.Background(), key)
		require.NoError(t, svc.checkBalanceEligibility(next, 42))
		require.EqualValues(t, 2, reads.Load(), "do not run the expired check, do not reuse a stale read")
	})
}
