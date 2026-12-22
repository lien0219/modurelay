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

	"github.com/stretchr/testify/require"
)

func newAdaptiveUserSlotBatch(cache ConcurrencyCache, store UserSlotBatchCache, poolSize int) *adaptiveUserSlotBatch {
	return newPacedUserSlotBatch(cache, store, poolSize, nil)
}

func dispatchRequestContext(ctx context.Context, gate *adaptiveDispatchGate, userID int64) (context.Context, *adaptiveAdmissionState) {
	state := &adaptiveAdmissionState{gate: gate, userID: userID}
	return context.WithValue(ctx, adaptiveAdmissionQueueBudgetKey{}, state), state
}

func dispatchOutstanding(g *adaptiveDispatchGate) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.outstanding
}

func requireDispatchDrained(t *testing.T, g *adaptiveDispatchGate) {
	t.Helper()
	g.mu.Lock()
	defer g.mu.Unlock()
	require.Zero(t, g.outstanding)
	require.Zero(t, g.active)
	for i := range g.lanes {
		require.Zero(t, g.lanes[i].active)
		require.Zero(t, g.lanes[i].population)
		require.Zero(t, g.lanes[i].ready.Len())
	}
	require.Empty(t, g.wallets)
}

// The caller can lose either context just after the initial Err check, even
// when both semaphores were uncontended.
type cancelAfterErrCheck struct {
	context.Context
	cancel context.CancelFunc
}

func (c cancelAfterErrCheck) Err() error {
	err := c.Context.Err()
	c.cancel()
	return err
}

func TestAdaptiveDispatchRechecksFastPathCancellation(t *testing.T) {
	for _, shutdown := range []bool{false, true} {
		t.Run(fmt.Sprintf("shutdown=%t", shutdown), func(t *testing.T) {
			g := newAdaptiveDispatchGate(1024, 640)
			req, lifecycle := context.Background(), context.Background()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			wantErr := context.Canceled
			if shutdown {
				lifecycle = cancelAfterErrCheck{ctx, cancel}
				wantErr = errUserSlotBatchStopped
			} else {
				req = cancelAfterErrCheck{ctx, cancel}
			}
			credit, err := g.take(req, lifecycle, 42, 500)
			if credit != nil {
				credit.release()
			}
			require.ErrorIs(t, err, wantErr)
			require.Nil(t, credit)
			requireDispatchDrained(t, g)
		})
	}
}

func TestAdaptiveDispatchPaces500UntilReservationWithoutHoldingForSSE(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const hot, limit = 42, 500
		started, proceed := make(chan struct{}), make(chan struct{})
		store := &dispatchDecidingSlotStore{}
		var redisSlots, redisRemoved atomic.Int64
		var first atomic.Bool
		store.acquire = func(_ context.Context, userID int64, requests []UserSlotBatchRequest) ([]bool, error) {
			if userID == hot && first.CompareAndSwap(false, true) {
				close(started)
				<-proceed
			}
			if len(requests) > UserSlotBatchMaxItems {
				t.Errorf("Redis batch grew to %d", len(requests))
			}
			redisSlots.Add(int64(len(requests)))
			return confirmUserSlotBatch(requests), nil
		}
		store.release = func(_ context.Context, _ int64, ids []string) error {
			redisRemoved.Add(int64(len(ids)))
			return nil
		}
		b := newAdaptiveUserSlotBatch(store, store, 64)
		defer b.stop()
		unblock := sync.OnceFunc(func() { close(proceed) })
		defer unblock()
		g := newAdaptiveDispatchGate(1024, 640)
		type result struct {
			ctx  context.Context
			slot *AcquireResult
			err  error
		}
		results := make(chan result, limit)
		acquire := func(i int) {
			ctx, _ := dispatchRequestContext(context.Background(), g, hot)
			slot, err := b.acquireWithDispatch(ctx, hot, UserSlotBatchRequest{RequestID: fmt.Sprint(i), Limit: limit})
			results <- result{ctx, slot, err}
		}
		go acquire(0)
		<-started
		for i := 1; i < limit; i++ {
			go acquire(i)
		}
		synctest.Wait()
		require.Empty(t, results)
		require.Equal(t, limit, dispatchOutstanding(g))
		require.EqualValues(t, g.walletActive-1, batchPending(b.acquires), "waiters have not entered Redis")
		extra, _ := dispatchRequestContext(context.Background(), g, hot)
		_, err := b.acquireWithDispatch(extra, hot, UserSlotBatchRequest{RequestID: "overload", Limit: limit})
		require.ErrorIs(t, err, errAdaptiveDispatchQueueFull)
		ordinary, state := dispatchRequestContext(context.Background(), g, hot+1)
		peer, err := b.acquireWithDispatch(ordinary, hot+1, UserSlotBatchRequest{RequestID: "ordinary", Limit: 5})
		require.NoError(t, err)
		require.True(t, peer.Acquired)
		require.Zero(t, state.spent.Load(), "ordinary request must not be paced behind the hot tenant")
		peer.ReleaseFunc() // failure/early return before preflight/hold

		unblock()
		slots := make([]*AcquireResult, 0, limit)
		for range limit {
			r := <-results
			require.NoError(t, r.err)
			require.True(t, r.slot.Acquired)
			slots = append(slots, r.slot)
			ReleaseAdaptiveAdmissionCredit(r.ctx) // first reserve attempt finished
		}
		requireDispatchDrained(t, g)
		require.EqualValues(t, limit+1, redisSlots.Load())
		require.EqualValues(t, 1, redisRemoved.Load(), "remaining Redis slots are still owned by the SSE handlers")
		for _, slot := range slots {
			slot.ReleaseFunc()
			slot.ReleaseFunc()
		}
		require.EqualValues(t, limit+1, redisRemoved.Load())
	})
}

func TestAdaptiveDispatchWaitCancellationDeadlineAndShutdownNeverReachRedis(t *testing.T) {
	for _, mode := range []string{"cancel", "budget-expired", "stop"} {
		t.Run(mode, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				const user = 42
				base, cancel := context.WithCancel(context.Background())
				defer cancel()
				store := &reservedUserSlotProbe{}
				b := newAdaptiveUserSlotBatch(store, store, 8)
				defer b.stop()
				g := newAdaptiveDispatchGate(128, 128)
				credits := make([]*adaptiveDispatchCredit, g.walletActive)
				for i := range credits {
					var err error
					credits[i], err = g.take(base, b.ctx, user, 500)
					require.NoError(t, err)
					defer credits[i].release()
				}
				ctx, state := dispatchRequestContext(base, g, user)
				state.spent.Store(int64(adaptiveDispatchQueueBudget - 10*time.Millisecond))
				errCh := make(chan error, 1)
				go func() {
					_, err := b.acquireWithDispatch(ctx, user, UserSlotBatchRequest{RequestID: "queued", Limit: 500})
					errCh <- err
				}()
				synctest.Wait()
				require.EqualValues(t, g.walletActive+1, dispatchOutstanding(g))
				var wantErr error
				switch mode {
				case "cancel":
					cancel()
					wantErr = context.Canceled
				case "stop":
					b.stop()
					wantErr = errUserSlotBatchStopped
				default:
					wantErr = errAdaptiveDispatchQueueTimeout
				}
				require.ErrorIs(t, <-errCh, wantErr)
				require.LessOrEqual(t, time.Duration(state.spent.Load()), adaptiveDispatchQueueBudget)
				require.Zero(t, store.direct.Load())
				require.Nil(t, state.credit.Load())
				require.EqualValues(t, g.walletActive, dispatchOutstanding(g))
			})
		})
	}
}

type dispatchDecidingSlotStore struct{ reservedUserSlotProbe }

func (p *dispatchDecidingSlotStore) AcquireUserSlot(ctx context.Context, userID int64, limit int, id string) (bool, error) {
	p.direct.Add(1)
	decisions, err := p.acquire(ctx, userID, []UserSlotBatchRequest{{RequestID: id, Limit: limit}})
	return err == nil && decisions[0], err
}

func (p *dispatchDecidingSlotStore) ReleaseUserSlot(ctx context.Context, userID int64, id string) error {
	return p.ReleaseUserSlots(ctx, userID, []string{id})
}

func TestAdaptiveDispatchReturnsCreditWithoutGuessingSlotOutcome(t *testing.T) {
	for _, tc := range []struct {
		name               string
		confirmed, allowed bool
	}{
		{name: "quota_denied", confirmed: true},
		{name: "unknown_reply"},
		{name: "acknowledged", confirmed: true, allowed: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := newAdaptiveDispatchGate(1024, 640)
			store := &dispatchDecidingSlotStore{}
			redisErr := errors.New("unknown Redis result")
			store.acquire = func(context.Context, int64, []UserSlotBatchRequest) ([]bool, error) {
				if !tc.confirmed {
					return nil, redisErr
				}
				return []bool{tc.allowed}, nil
			}
			removed := make(chan string, 2)
			store.release = func(_ context.Context, _ int64, ids []string) error {
				for _, id := range ids {
					removed <- id
				}
				return nil
			}
			b := newAdaptiveUserSlotBatch(store, store, 64)
			defer b.stop()
			ctx, state := dispatchRequestContext(context.Background(), g, 42)
			result, err := b.acquireWithDispatch(ctx, 42, UserSlotBatchRequest{RequestID: "exact-id", Limit: 500})
			switch {
			case !tc.confirmed:
				require.ErrorIs(t, err, redisErr)
				require.Nil(t, result)
			case !tc.allowed:
				require.NoError(t, err)
				require.False(t, result.Acquired)
			default:
				require.NoError(t, err)
				require.True(t, result.Acquired)
				require.NotNil(t, state.credit.Load())
				var wg sync.WaitGroup
				wg.Go(func() { ReleaseAdaptiveAdmissionCredit(ctx) }) // first hold completed, rejected, or skipped
				wg.Go(result.ReleaseFunc)                             // original slot cleanup races with it
				wg.Wait()
				require.Len(t, removed, 1)
				require.Equal(t, "exact-id", <-removed)
			}
			require.Nil(t, state.credit.Load())
			require.Empty(t, removed)
			require.EqualValues(t, 1, store.direct.Load(), "no second acquire on an uncertain result")
			requireDispatchDrained(t, g)
		})
	}
}

func TestAdaptiveDispatchChargesDelayOnlyWhileQueued(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := newAdaptiveDispatchGate(128, 128)
		const user = 42
		lifecycle := context.Background()
		credits := make([]*adaptiveDispatchCredit, g.walletActive)
		for i := range credits {
			var err error
			credits[i], err = g.take(context.Background(), lifecycle, user, 500)
			require.NoError(t, err)
		}
		ctx, state := dispatchRequestContext(context.Background(), g, user)
		type result struct {
			credit *adaptiveDispatchCredit
			err    error
		}
		results := make(chan result, 1)
		go func() {
			credit, err := g.take(ctx, lifecycle, user, 500)
			results <- result{credit, err}
		}()
		synctest.Wait()
		time.Sleep(20 * time.Millisecond)
		credits[0].release()
		r := <-results
		require.NoError(t, r.err)
		require.Equal(t, 20*time.Millisecond, time.Duration(state.spent.Load()))
		time.Sleep(time.Second) // work after admission is not queue time
		r.credit.release()
		require.Equal(t, 20*time.Millisecond, time.Duration(state.spent.Load()))
		for _, p := range credits[1:] {
			p.release()
		}
		requireDispatchDrained(t, g)
	})
}

func TestAdaptiveDispatchCanceledRedisReplyRemovesOnlyConfirmedSlot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := newAdaptiveDispatchGate(1024, 640)
		store := &dispatchDecidingSlotStore{}
		started, proceed := make(chan struct{}), make(chan struct{})
		unblock := sync.OnceFunc(func() { close(proceed) })
		store.acquire = func(context.Context, int64, []UserSlotBatchRequest) ([]bool, error) {
			close(started)
			<-proceed
			return []bool{true}, nil
		}
		removed := make(chan string, 2)
		store.release = func(_ context.Context, _ int64, ids []string) error {
			for _, id := range ids {
				removed <- id
			}
			return nil
		}
		b := newAdaptiveUserSlotBatch(store, store, 64)
		defer b.stop()
		defer unblock()
		parent, cancel := context.WithCancel(context.Background())
		defer cancel()
		ctx, state := dispatchRequestContext(parent, g, 42)
		errs := make(chan error, 1)
		go func() {
			_, err := b.acquireWithDispatch(ctx, 42, UserSlotBatchRequest{RequestID: "abandoned-id", Limit: 500})
			errs <- err
		}()
		<-started
		cancel()
		require.ErrorIs(t, <-errs, context.Canceled)
		require.Nil(t, state.credit.Load())
		requireDispatchDrained(t, g)
		require.Empty(t, removed)
		unblock()
		synctest.Wait()
		require.Len(t, removed, 1)
		require.Equal(t, "abandoned-id", <-removed)
	})
}
