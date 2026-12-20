package service

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestAdaptiveUserSlotAdmissionAbsorbs200WithoutLargeRedisBatches(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const hot = 42
		const burst = 200
		cache := &adaptiveSlotProbe{blockUser: hot, started: make(chan struct{}), proceed: make(chan struct{})}
		batches := make(chan int, burst)
		cache.acquire = func(_ context.Context, user int64, requests []UserSlotBatchRequest) ([]bool, error) {
			require.EqualValues(t, hot, user)
			batches <- len(requests)
			return confirmUserSlotBatch(requests), nil
		}
		cfg := &config.Config{}
		cfg.Gateway.Admission.AdaptiveUserSlotBatchEnabled = true
		cfg.Redis.PoolSize = 32
		svc, err := ProvideConcurrencyService(cache, nil, cfg)
		require.NoError(t, err)
		defer svc.Stop()
		unblock := sync.OnceFunc(func() { close(cache.proceed) })
		defer unblock()
		type outcome struct {
			slot *AcquireResult
			err  error
		}
		outcomes := make(chan outcome, burst)
		run := func() {
			slot, err := svc.AcquireUserSlot(context.Background(), hot, 500)
			outcomes <- outcome{slot, err}
		}
		go run()
		<-cache.started
		for range burst - 1 {
			go run()
		}
		synctest.Wait()
		// The previous 64-item pending cap rejected the rest before Redis.
		require.Empty(t, outcomes, "200 simultaneous authorized requests must not overflow behind a single outstanding command")
		ordinary, err := svc.AcquireUserSlot(context.Background(), hot+1, 5)
		require.NoError(t, err)
		require.True(t, ordinary.Acquired, "a hot tenant must not block an unrelated user")
		ordinary.ReleaseFunc()
		unblock()
		for range burst {
			result := <-outcomes
			require.NoError(t, result.err)
			require.True(t, result.slot.Acquired)
			result.slot.ReleaseFunc()
		}
		var batched int
		for len(batches) > 0 {
			n := <-batches
			require.LessOrEqual(t, n, UserSlotBatchMaxItems)
			batched += n
		}
		require.Equal(t, burst-1, batched)
	})
}

func TestAdaptiveBalanceAdmissionAbsorbs200WithoutUnboundedSQLTurns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const hot = 42
		const burst = 200
		started, proceed := make(chan struct{}), make(chan struct{})
		firstRead := sync.OnceFunc(func() { close(started); <-proceed })
		unblock := sync.OnceFunc(func() { close(proceed) })
		var reads atomic.Int64
		store := &reservedBalanceBatchStoreProbe{getBalance: func(_ context.Context, user int64) (float64, error) {
			reads.Add(1)
			if user == hot {
				firstRead()
			}
			return 1000, nil
		}}
		cfg := &config.Config{}
		cfg.Database.MaxOpenConns = 16
		cfg.Billing.InflightReservation = config.InflightReservationConfig{Enabled: true, EnforceBalanceLimitOnFirstReservation: true, AdaptiveBatchEnabled: true}
		svc := NewBillingCacheService(nil, store, nil, nil, nil, nil, cfg, nil)
		defer svc.Stop()
		defer unblock()
		results := make(chan error, burst)
		read := func() { results <- svc.checkBalanceEligibility(context.Background(), hot) }
		go read()
		<-started
		for range burst - 1 {
			go read()
		}
		synctest.Wait()
		require.Empty(t, results, "Redis success must not move the 200-request rejection to balance reads")
		require.NoError(t, svc.checkBalanceEligibility(context.Background(), hot+1))
		unblock()
		for range burst {
			require.NoError(t, <-results)
		}
		require.EqualValues(t, 4, reads.Load(), "a singleton hot read, an ordinary read, and two bounded hot batches")
	})
}

func TestAdaptiveAdmissionWaitSharesOnlyQueueTimeAndCannotStartExpiredWork(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cfg := &config.Config{}
		cfg.Database.MaxOpenConns = 16
		cfg.Gateway.Admission.AdaptiveUserSlotBatchEnabled = true
		cfg.Billing.InflightReservation = config.InflightReservationConfig{Enabled: true, EnforceBalanceLimitOnFirstReservation: true, AdaptiveBatchEnabled: true}
		svc := NewBillingCacheService(nil, &reservedBalanceBatchStoreProbe{}, nil, nil, nil, nil, cfg, nil)
		defer svc.Stop()
		parent, stop := context.WithTimeout(context.Background(), time.Second)
		defer stop()
		ctx, enabled := svc.WithAdaptiveAdmissionQueueBudget(parent, nil)
		require.True(t, enabled)
		require.Equal(t, adaptiveAdmissionQueueBudget(ctx), adaptiveAdmissionQueueBudget(mustRetainAdaptiveAdmissionBudget(t, svc, ctx)))

		redisWait := startAdaptiveAdmissionWait(ctx, adaptiveUserSlotQueueWait)
		time.Sleep(80 * time.Millisecond)
		var redisClaimed atomic.Bool
		require.True(t, redisWait.claim(&redisClaimed))
		// Eligibility inherits queue time only. Redis execution must not cancel
		// this request or consume the budget used to wait for SQL work.
		time.Sleep(140 * time.Millisecond)
		redisWait.charge()
		readWait := startAdaptiveAdmissionWait(ctx, durableBalanceBatchQueueWait)
		require.Equal(t, durableBalanceBatchQueueWait, readWait.duration(0))
		time.Sleep(65 * time.Millisecond)
		var readClaimed atomic.Bool
		require.True(t, readWait.claim(&readClaimed))
		readWait.charge()

		holdWait := startAdaptiveAdmissionWait(ctx, adaptiveWalletHoldQueueWait)
		require.Equal(t, 105*time.Millisecond, holdWait.duration(0))
		time.Sleep(105 * time.Millisecond)
		var holdClaimed atomic.Bool
		require.False(t, holdWait.claim(&holdClaimed), "a worker must not start a late write even if the timer is delayed")
		require.False(t, holdClaimed.Load(), "the waiter can still own timeout delivery")
		require.NoError(t, ctx.Err())
		d, ok := ctx.Deadline()
		original, _ := parent.Deadline()
		require.True(t, ok)
		require.Equal(t, original, d)
	})
}

func mustRetainAdaptiveAdmissionBudget(t *testing.T, s *BillingCacheService, ctx context.Context) context.Context {
	t.Helper()
	retained, enabled := s.WithAdaptiveAdmissionQueueBudget(ctx, nil)
	require.True(t, enabled)
	return retained
}

func TestTenantBatchQueueKeepsFollowUpHeadroom(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := make(chan struct{})
		unblock := sync.OnceFunc(func() { close(start) })
		started := make(chan struct{})
		results := make(chan int, 8)
		q := newTenantBatchQueue(1, tenantBatchLimits{depth: 6, perUser: 4, batchSize: 2}, func(_ int64, jobs []int) {
			if jobs[0] == 0 {
				close(started)
				<-start
			}
			for _, job := range jobs {
				results <- job
			}
		})
		defer func() { unblock(); q.close(); q.wait() }()
		require.True(t, q.submit(1, 0))
		<-started
		for i := 1; i <= 3; i++ {
			require.True(t, q.submitWithHeadroom(1, i, tenantBatchReadOnly, 2, 1))
		}
		require.False(t, q.submitWithHeadroom(1, 100, tenantBatchReadOnly, 2, 1), "reads leave one slot for that wallet's holds")
		require.True(t, q.submitWithHeadroom(2, 4, tenantBatchMain, 2, 1))
		require.False(t, q.submitWithHeadroom(3, 100, tenantBatchMain, 2, 1), "reads leave two process slots for holds")
		require.True(t, q.submit(1, 5))
		require.True(t, q.submit(3, 6))
		require.False(t, q.submit(2, 100), "protected work cannot overrun the hard instance cap")
		unblock()
		for _, want := range []int{0, 1, 2, 4, 6, 5, 3} {
			require.Equal(t, want, <-results, "a replenished lane goes behind other ready work")
		}
		q.close()
		q.wait()
		require.Empty(t, q.tenants, "both lanes share and release one user record")
	})
}

type blockedAdaptiveHoldProbe struct {
	reservedBalanceBatchStoreProbe
	userID  int64
	started chan struct{}
	proceed chan struct{}
	blocked atomic.Bool
}

func (p *blockedAdaptiveHoldProbe) ReserveDurableBalance(ctx context.Context, userID int64, _ string, _ string, _, _ decimal.Decimal, _ bool) (bool, error) {
	p.regularHolds.Add(1)
	if userID == p.userID && p.blocked.CompareAndSwap(false, true) {
		close(p.started)
		select {
		case <-p.proceed:
		case <-ctx.Done():
			return false, ctx.Err()
		}
	}
	return true, nil
}

func TestAdaptiveBalanceReadDoesNotWaitForWalletWrite(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const hot int64 = 701
		store := &blockedAdaptiveHoldProbe{userID: hot, started: make(chan struct{}), proceed: make(chan struct{})}
		cfg := &config.Config{}
		cfg.Database.MaxOpenConns = 16
		cfg.Billing.InflightReservation = config.InflightReservationConfig{Enabled: true, EnforceBalanceLimitOnFirstReservation: true, AdaptiveBatchEnabled: true}
		svc := NewBillingCacheService(nil, store, nil, nil, nil, nil, cfg, nil)
		defer svc.Stop()
		unblock := sync.OnceFunc(func() { close(store.proceed) })
		defer unblock()

		holds := make(chan error, 2)
		reserve := func() {
			hold, err := svc.ReserveInflight(context.Background(), &User{ID: hot}, nil, nil, .15)
			if hold != nil {
				hold.HandlerDone()
			}
			holds <- err
		}
		go reserve()
		<-store.started
		go reserve()
		reads := make(chan error, 2)
		go func() { reads <- svc.checkBalanceEligibility(context.Background(), hot) }()
		go func() { reads <- svc.checkBalanceEligibility(context.Background(), hot+1) }()
		synctest.Wait()
		require.Len(t, reads, 2, "an outstanding hold must not stop non-authorizing reads")
		require.NoError(t, <-reads)
		require.NoError(t, <-reads)
		require.EqualValues(t, 1, store.regularHolds.Load(), "only one hold writer per wallet is allowed")
		require.Empty(t, holds)
		unblock()
		require.NoError(t, <-holds)
		require.NoError(t, <-holds)
	})
}

func TestAdaptiveBalanceRetryAbsorbsConsecutiveMissesWithoutGrowingProcessBudget(t *testing.T) {
	cfg := &config.Config{}
	cfg.Database.MaxOpenConns = 20
	cfg.Billing.InflightReservation = config.InflightReservationConfig{Enabled: true, EnforceBalanceLimitOnFirstReservation: true, AdaptiveBatchEnabled: true}
	svc := NewBillingCacheService(nil, &reservedBalanceBatchStoreProbe{}, nil, nil, nil, nil, cfg, nil)
	defer svc.Stop()
	b := svc.adaptiveBalanceBatch
	const hot int64 = 42
	turn := b.queue.limits.batchSize
	for range 2 * turn {
		require.True(t, b.takeRetryTicket(hot), "space for two consecutive pre-write misses if peers retain credit")
	}
	require.False(t, b.takeRetryTicket(hot), "one wallet cannot keep more than two turns of retries")
	process := cap(svc.durableBalanceAdmission.slots) * DurableBalanceBatchMaxItems
	for range process - 2*turn {
		require.True(t, b.takeRetryTicket(hot+1))
	}
	require.False(t, b.takeRetryTicket(hot+2), "no increase to the process-wide sleeping retry cap")
	b.releaseRetryTicket(hot)
	require.True(t, b.takeRetryTicket(hot+2))
}

func TestAdaptiveBalanceHoldUsesLongerQueueAllowanceOnlyWithSharedBudget(t *testing.T) {
	for _, shared := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			const hot int64 = 701
			store := &blockedAdaptiveHoldProbe{userID: hot, started: make(chan struct{}), proceed: make(chan struct{})}
			cfg := &config.Config{}
			cfg.Database.MaxOpenConns = 16
			cfg.Gateway.Admission.AdaptiveUserSlotBatchEnabled = shared
			cfg.Billing.InflightReservation = config.InflightReservationConfig{Enabled: true, EnforceBalanceLimitOnFirstReservation: true, AdaptiveBatchEnabled: true}
			svc := NewBillingCacheService(nil, store, nil, nil, nil, nil, cfg, nil)
			defer svc.Stop()
			unblock := sync.OnceFunc(func() { close(store.proceed) })
			defer unblock()
			results := make(chan error, 2)
			reserve := func() {
				ctx, active := svc.WithAdaptiveAdmissionQueueBudget(context.Background(), nil)
				if active != shared {
					results <- errors.New("unexpected adaptive budget")
					return
				}
				hold, err := svc.ReserveInflight(ctx, &User{ID: hot}, nil, nil, 1)
				if hold != nil {
					hold.HandlerDone()
				}
				results <- err
			}
			go reserve()
			<-store.started
			go reserve()
			synctest.Wait()
			time.Sleep(125 * time.Millisecond)
			synctest.Wait()
			if shared {
				require.Empty(t, results, "already-eligible work tolerates one longer preceding wallet transaction")
			} else {
				require.Len(t, results, 1)
				require.ErrorIs(t, <-results, ErrBillingAdmissionBusy)
			}
			unblock()
			require.NoError(t, <-results)
			if shared {
				require.NoError(t, <-results)
			}
		})
	}
}
