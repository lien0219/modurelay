package service

import (
	"context"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

func TestElasticDispatchGuardsAndFallback(t *testing.T) {
	cfg := jitterAdmissionConfig()
	a := &cfg.Gateway.Admission
	a.InstanceRegularLimit = 4800
	a.InstanceBurstLimit = 2400
	a.RegularUserInstanceLimit = 1000
	cfg.Gateway.RequestBodyMemoryBudgetBytes = 1 << 30
	for _, tc := range []struct {
		policy string
		cap    int
		bytes  int64
		want   int
	}{
		{"auto", 0, 1 << 30, 4800}, {"auto", 3000, 1 << 30, 3000}, {"auto", 6000, 128 << 20, 2048},
		{"fixed", 0, 1 << 30, 1024}, {"auto", 0, 0, 1024},
	} {
		a.DispatchPolicy, a.DispatchMaxOutstanding, cfg.Gateway.RequestBodyMemoryBudgetBytes = tc.policy, tc.cap, tc.bytes
		g := newAdaptiveDispatchGate(1024, 1792)
		g.configure(cfg, 1024, 1792)
		require.Equal(t, tc.want, g.instanceOutstanding)
		require.Equal(t, tc.want, g.lanes[0].capacity+g.lanes[1].capacity)
		if tc.want == 1024 {
			require.Zero(t, g.control.target)
			require.Equal(t, 512, g.walletOutstanding)
		} else {
			require.Equal(t, tc.want/2, g.lanes[0].capacity)
			require.Equal(t, 384, g.walletLimit())
		}
	}
}

func TestElasticDispatchFairOrderAndExactCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := newAdaptiveDispatchGate(128, 128)
		g.control = newDispatchControl(4, 100)
		bg := context.Background()
		acquire := func(id int64) *adaptiveDispatchCredit {
			p, err := g.take(bg, bg, id, 64)
			require.NoError(t, err)
			return p
		}
		active := []*adaptiveDispatchCredit{acquire(1), acquire(1), acquire(2), acquire(2)}
		type result struct {
			seq    int
			credit *adaptiveDispatchCredit
			err    error
		}
		got := make(chan result, 6)
		enqueue := func(ctx context.Context, id int64, seq int) {
			go func() { p, err := g.take(ctx, bg, id, 64); got <- result{seq, p, err} }()
			synctest.Wait()
		}
		cancelCtx, cancel := context.WithCancel(bg)
		defer cancel()
		enqueue(bg, 3, 1)
		enqueue(cancelCtx, 3, 2)
		enqueue(bg, 3, 3)
		enqueue(bg, 4, 4)
		enqueue(bg, 4, 5)
		cancel()
		c := <-got
		require.ErrorIs(t, c.err, context.Canceled)
		require.Equal(t, 2, c.seq)
		for i, want := range []int{1, 4, 3, 5} {
			active[i].release()
			r := <-got
			require.NoError(t, r.err)
			require.Equal(t, want, r.seq)
			active[i] = r.credit
		}
		for _, p := range active {
			p.release()
		}
		requireDispatchDrained(t, g)
	})
}

func TestElasticDispatchIsolationAndConcurrentShutdown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := newAdaptiveDispatchGate(128, 128)
		cfg := jitterAdmissionConfig()
		cfg.Gateway.RequestBodyMemoryBudgetBytes = 1 << 30
		a := &cfg.Gateway.Admission
		a.InstanceRegularLimit = 512
		a.RegularUserInstanceLimit = 64
		a.InstanceBurstLimit = 256
		a.BurstUserInstanceLimit = 200
		g.configure(cfg, 128, 128)
		root, stop := context.WithCancel(context.Background())
		defer stop()
		type outcome struct {
			p   *adaptiveDispatchCredit
			err error
		}
		ch := make(chan outcome, 256)
		for i := range 256 {
			go func() { p, err := g.take(root, root, int64(1+i%2), 500); ch <- outcome{p, err} }()
		}
		synctest.Wait()
		require.Len(t, ch, 48, "reserve one quarter of execution for ordinary users even with multiple hot wallets")
		_, err := g.take(root, root, 3, 500)
		require.ErrorIs(t, err, errAdaptiveDispatchQueueFull)
		normal, err := g.take(root, root, 4, 10)
		require.NoError(t, err)
		normal.release()
		stop()
		for range 256 {
			r := <-ch
			if r.p != nil {
				require.NoError(t, r.err)
				r.p.release()
			} else {
				require.ErrorIs(t, r.err, context.Canceled)
			}
		}
		requireDispatchDrained(t, g)
	})
}

func TestElasticDispatchControlHysteresisAndRecovery(t *testing.T) {
	c := newDispatchControl(128, 100)
	now := time.Unix(1000, 0)
	window := func(n int) {
		for i := range 4 {
			c.record(now, dispatchWrite, i < n)
		}
		for range 200 {
			c.record(now, dispatchRedis, false)
		}
		now = now.Add(time.Second)
	}
	window(4)
	window(0)
	window(4)
	window(4)
	require.Equal(t, 128, c.window, "a single jitter window must not cut capacity")
	window(4)
	require.Equal(t, 96, c.window, "fast Redis cannot mask slow PG")
	for range 24 {
		window(4)
	}
	require.Equal(t, 32, c.window)
	now = now.Add(time.Minute)
	window(0)
	require.Equal(t, 32, c.window, "idle time is not evidence of recovery")
	window(0)
	window(0)
	require.Equal(t, 48, c.window)
	for range 24 {
		window(0)
	}
	require.Equal(t, 128, c.window)
}

func TestElasticDispatchDecreaseDoesNotRevokeAndRecoveryWakesQueue(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := newAdaptiveDispatchGate(128, 128)
		g.control = newDispatchControl(8, 100)
		bg := context.Background()
		var active []*adaptiveDispatchCredit
		for i := range 8 {
			p, err := g.take(bg, bg, int64(i+1), 10)
			require.NoError(t, err)
			active = append(active, p)
		}
		for range 2 {
			for range 3 {
				g.observe(dispatchRead, time.Now().Add(-200*time.Millisecond), nil)
			}
			time.Sleep(time.Second)
		}
		g.observe(dispatchRead, time.Now(), nil)
		require.Equal(t, 6, g.control.window)
		require.Equal(t, 8, dispatchOutstanding(g))
		for range 2 {
			active[0].release()
			active = active[1:]
		}
		for range 2 {
			for range 5 {
				g.observe(dispatchRead, time.Now(), nil)
			}
			time.Sleep(time.Second)
		}
		got := make(chan *adaptiveDispatchCredit, 1)
		go func() { p, _ := g.take(bg, bg, 25, 10); got <- p }()
		synctest.Wait()
		require.Empty(t, got)
		g.observe(dispatchRead, time.Now(), nil)
		require.Equal(t, 7, g.control.window)
		next := <-got
		require.NotNil(t, next)
		next.release()
		for _, p := range active {
			p.release()
		}
		requireDispatchDrained(t, g)
	})
}

func TestElasticRedisBurstReturnsInBoundedBatches(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cfg := jitterAdmissionConfig()
		cfg.Gateway.RequestBodyMemoryBudgetBytes = 1 << 30
		cfg.Gateway.Admission.InstanceRegularLimit = 4800
		cfg.Gateway.Admission.RegularUserInstanceLimit = 1000
		cfg.Gateway.Admission.InstanceBurstLimit = 2400
		cfg.Gateway.Admission.BurstUserInstanceLimit = 2200
		const n = 2200
		started, proceed := make(chan struct{}), make(chan struct{})
		var calls, items atomic.Int64
		cache := &dispatchDecidingSlotStore{}
		cache.release = func(_ context.Context, _ int64, ids []string) error {
			if calls.Add(1) == 1 {
				close(started)
				<-proceed
			}
			if len(ids) > UserSlotBatchMaxItems {
				t.Errorf("oversized release %d", len(ids))
			}
			items.Add(int64(len(ids)))
			return nil
		}
		svc, err := ProvideConcurrencyService(cache, nil, cfg)
		require.NoError(t, err)
		defer svc.Stop()
		unblock := sync.OnceFunc(func() { close(proceed) })
		defer unblock()
		var wg sync.WaitGroup
		for i := range n {
			wg.Go(func() { svc.adaptiveUserSlots.release(42, strconv.Itoa(i)) })
			if i == 0 {
				<-started
			}
		}
		synctest.Wait()
		require.EqualValues(t, 1, calls.Load(), "do not turn a hot wallet drain into thousands of individual commands")
		unblock()
		wg.Wait()
		require.EqualValues(t, n, items.Load())
		require.EqualValues(t, 1+(n-1+63)/64, calls.Load())
	})
}

// This is grant and journal capacity accounting, not a socket benchmark.
// Keep all 400k caller references live at once, then drain and return grants.
func TestElasticMixedGrantAccounting400K(t *testing.T) {
	if os.Getenv("MODURELAY_RUN_CAPACITY_LADDER") != "1" {
		t.Skip("isolated capacity ladder not requested")
	}
	const replicas = 100
	cfg := jitterAdmissionConfig()
	a := &cfg.Gateway.Admission
	a.SiteRegularLimit = 489600
	a.InstanceRegularLimit = 4800
	a.InstanceBurstLimit = 720
	a.RegularUserInstanceLimit = 512
	a.BurstUserInstanceLimit = 720
	cfg.Billing.DurableUsageSettlement.MaxInFlight = 4800
	cfg.Billing.DurableUsageSettlement.MaxInFlightPerUser = 720
	store := &gatewayAdmissionStoreProbe{}
	var gates []*GatewayAdmission
	var journals []*durableUsageRuntime
	var done []func()
	var tickets []*durableUsageTicket
	var ordinary, hot int64
	now := time.Now()
	for i := range replicas {
		g, err := NewGatewayAdmission(t.Context(), *a, store, "mixed")
		require.NoError(t, err)
		gates = append(gates, g)
		j := newDurableUsageRuntime(nil, cfg, nil, nil, nil, nil)
		j.health.Store(&durableUsageHealth{checkedAt: now})
		journals = append(journals, j)
		for n := range 4000 {
			uid, limit := int64(100+(i*3400+n)/20), 20
			if n >= 3400 {
				uid, limit = 42, 60000
			}
			release, err := g.Acquire(uid, limit)
			if err != nil {
				t.Fatal(err)
			}
			ticket, err := j.admit(uid, limit, now)
			if err != nil {
				t.Fatal(err)
			}
			done = append(done, release)
			tickets = append(tickets, ticket)
		}
		snap := g.Snapshot()
		ordinary += snap.RegularActive
		hot += snap.BurstActive
		require.Equal(t, snap.RegularActive, j.regularPublisher.active.Load())
		require.Equal(t, snap.BurstActive, j.reservedPublisher.active.Load())
	}
	require.EqualValues(t, 340000, ordinary)
	require.EqualValues(t, 60000, hot)
	for i := range done {
		tickets[i].release()
		done[i]()
	}
	for i, g := range gates {
		require.NoError(t, g.Close(t.Context()))
		require.Zero(t, journals[i].regularPublisher.active.Load())
		require.Zero(t, journals[i].reservedPublisher.active.Load())
	}
	require.Equal(t, store.claims.Load(), store.releases.Load())
}

func TestElasticDispatchIgnoresBusinessDenialsAndReactsToSettlement(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cfg := jitterAdmissionConfig()
		cfg.Gateway.RequestBodyMemoryBudgetBytes = 1 << 30
		cfg.Gateway.Admission.InstanceRegularLimit = 4800
		svc := NewBillingCacheService(nil, &reservedBalanceBatchStoreProbe{}, nil, nil, nil, nil, cfg, nil)
		defer svc.Stop()
		g := svc.adaptiveBalanceBatch.dispatch
		initial := g.control.window
		for range 3 {
			for _, err := range []error{context.Canceled, ErrDurableBalanceSettlementBacklog, ErrInsufficientBalance, ErrDurableBalanceWalletLockBusy} {
				g.observe(dispatchWrite, time.Now().Add(-time.Second), err)
			}
			time.Sleep(time.Second)
		}
		require.True(t, g.control.since.IsZero())
		for range 2 {
			for range 3 {
				svc.observeDispatchSQL(dispatchSettle, time.Now().Add(-time.Second), nil)
			}
			time.Sleep(time.Second)
		}
		g.observe(dispatchRedis, time.Now(), nil)
		require.Less(t, g.control.window, initial)
	})
}

// Three full turns may be in flight under one elastic window. Force all of
// them to encounter a proven lock miss before the first sleeper wakes.
func TestElasticWalletThreePrewriteMisses(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cfg := jitterAdmissionConfig()
		cfg.Database.MaxOpenConns = 40 // 32 business connections = eight SQL workers, 512 retry tickets
		cfg.Gateway.RequestBodyMemoryBudgetBytes = 1 << 30
		cfg.Gateway.Admission.InstanceRegularLimit = 4800
		store := &blockedAdaptiveHoldProbe{userID: 42, started: make(chan struct{}), proceed: make(chan struct{})}
		var turns atomic.Int64
		writes := map[string]int{}
		store.write = func(_ context.Context, items []DurableBalanceBatchItem) ([]DurableBalanceBatchDecision, error) {
			if turns.Add(1) <= 3 {
				return nil, ErrDurableBalanceWalletLockBusy
			}
			for _, item := range items {
				writes[item.ReservationID]++
			}
			return allowReservedBatch(items), nil
		}
		svc := NewBillingCacheService(nil, store, nil, nil, nil, nil, cfg, nil)
		defer svc.Stop()
		unblock := sync.OnceFunc(func() { close(store.proceed) })
		defer unblock()
		key := &APIKey{User: &User{ID: 42, Concurrency: 500}}
		const n = 3 * DurableAdaptiveBalanceBatchMaxItems
		done := make(chan error, n+1)
		submit := func() {
			ctx, _ := svc.WithAdaptiveAdmissionQueueBudget(context.Background(), key)
			hold, err := svc.ReserveInflight(ctx, key.User, nil, nil, .01)
			hold.HandlerDone()
			done <- err
		}
		go submit()
		<-store.started
		for range n {
			go submit()
		}
		synctest.Wait()
		unblock()
		var denied int
		for range n + 1 {
			if err := <-done; err != nil {
				require.ErrorIs(t, err, ErrBillingAdmissionBusy)
				denied++
			}
		}
		synctest.Wait()
		require.Zero(t, denied)
		for _, count := range writes {
			require.Equal(t, 1, count)
		}
		require.EqualValues(t, n+1, len(writes)+int(store.regularHolds.Load()))
		batch := svc.adaptiveBalanceBatch
		batch.retryMu.Lock()
		retryCount, retryUsers := batch.retryCount, len(batch.retryUsers)
		batch.retryMu.Unlock()
		require.Zero(t, retryCount)
		require.Zero(t, retryUsers)
		for range n {
			require.True(t, batch.takeRetryTicket(42))
		}
		require.False(t, batch.takeRetryTicket(42))
		for range 128 {
			require.True(t, batch.takeRetryTicket(43))
		}
		require.False(t, batch.takeRetryTicket(44), "the process bound must not grow")
		for range n {
			batch.releaseRetryTicket(42)
		}
		for range 128 {
			batch.releaseRetryTicket(43)
		}
	})
}
