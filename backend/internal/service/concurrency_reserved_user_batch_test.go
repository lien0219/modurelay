package service

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

type reservedUserSlotProbe struct {
	ConcurrencyCache
	direct  atomic.Int64
	acquire func(context.Context, int64, []UserSlotBatchRequest) ([]bool, error)
	release func(context.Context, int64, []string) error
}

func (p *reservedUserSlotProbe) AcquireUserSlot(_ context.Context, _ int64, _ int, _ string) (bool, error) {
	p.direct.Add(1)
	return true, nil
}
func (*reservedUserSlotProbe) ReleaseUserSlot(context.Context, int64, string) error   { return nil }
func (*reservedUserSlotProbe) CleanupStaleProcessSlots(context.Context, string) error { return nil }
func (p *reservedUserSlotProbe) AcquireUserSlots(ctx context.Context, userID int64, items []UserSlotBatchRequest) ([]bool, error) {
	if p.acquire != nil {
		return p.acquire(ctx, userID, items)
	}
	return confirmUserSlotBatch(items), nil
}
func (p *reservedUserSlotProbe) ReleaseUserSlots(ctx context.Context, userID int64, ids []string) error {
	if p.release != nil {
		return p.release(ctx, userID, ids)
	}
	return nil
}
func confirmUserSlotBatch(items []UserSlotBatchRequest) []bool {
	accepted := make([]bool, len(items))
	for i := range accepted {
		accepted[i] = true
	}
	return accepted
}

func newUserSlotBatchFixture(t *testing.T, cache ConcurrencyCache, depth int) (*ConcurrencyService, context.Context) {
	t.Helper()
	cfg := &config.Config{Deployment: config.DeploymentConfig{Profile: config.DeploymentProfileCluster}}
	cfg.Gateway.Admission = config.GatewayAdmissionConfig{Enabled: true, ReservedUserID: 42, InstanceReservedLimit: depth, ReservedUserSlotBatchEnabled: true}
	s, err := ProvideConcurrencyService(cache, nil, cfg)
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	t.Cleanup(s.Stop)
	t.Cleanup(cancel)
	return s, ctx
}

func awaitUserSlotBatch[T any](t *testing.T, ctx context.Context, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-ctx.Done():
		t.Fatal("deadline waiting for the slot batch fixture")
		var zero T
		return zero
	}
}

func TestReservedUserSlotBatchCoalescesAndLeavesOrdinaryUsersOnSinglePath(t *testing.T) {
	begun, continueAcquiring := make(chan struct{}), make(chan struct{})
	sizes := make(chan int, 16)
	released := make(chan []string, 16)
	var first atomic.Bool
	cache := &reservedUserSlotProbe{
		acquire: func(ctx context.Context, _ int64, items []UserSlotBatchRequest) ([]bool, error) {
			sizes <- len(items)
			if first.CompareAndSwap(false, true) {
				close(begun)
				select {
				case <-continueAcquiring:
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			}
			return confirmUserSlotBatch(items), nil
		},
		release: func(_ context.Context, _ int64, ids []string) error { released <- ids; return nil },
	}
	s, ctx := newUserSlotBatchFixture(t, cache, 16)
	type outcome struct {
		res *AcquireResult
		err error
	}
	results := make(chan outcome, 17)
	acquire := func() { res, err := s.AcquireUserSlot(ctx, 42, 50); results <- outcome{res, err} }
	go acquire()
	awaitUserSlotBatch(t, ctx, begun)
	for range 16 {
		go acquire()
	}
	require.Eventually(t, func() bool { return len(s.reservedUserSlots.acquires) == 16 }, time.Second, time.Millisecond)
	_, err := s.AcquireUserSlot(ctx, 42, 50)
	require.ErrorIs(t, err, ErrUserSlotBatchBusy)
	peer, err := s.AcquireUserSlot(ctx, 43, 3)
	require.NoError(t, err)
	require.True(t, peer.Acquired)
	peer.ReleaseFunc()
	require.EqualValues(t, 1, cache.direct.Load())
	close(continueAcquiring)
	var releases []func()
	for range 17 {
		got := awaitUserSlotBatch(t, ctx, results)
		require.NoError(t, got.err)
		require.True(t, got.res.Acquired)
		releases = append(releases, got.res.ReleaseFunc)
	}
	require.Equal(t, 1, awaitUserSlotBatch(t, ctx, sizes))
	require.Equal(t, 16, awaitUserSlotBatch(t, ctx, sizes))
	var wg sync.WaitGroup
	for _, release := range releases {
		wg.Go(func() { release(); release() })
	}
	wg.Wait()
	slots := map[string]struct{}{}
	for len(released) > 0 {
		for _, id := range <-released {
			require.NotContains(t, slots, id)
			slots[id] = struct{}{}
		}
	}
	require.Len(t, slots, 17, "complete handlers release only their own slot, once")
}

func TestReservedUserSlotBatchSkipsExpiredQueueItem(t *testing.T) {
	begun, unblock := make(chan struct{}), make(chan struct{})
	var first atomic.Bool
	var touched atomic.Int64
	cache := &reservedUserSlotProbe{acquire: func(ctx context.Context, _ int64, items []UserSlotBatchRequest) ([]bool, error) {
		touched.Add(int64(len(items)))
		if first.CompareAndSwap(false, true) {
			close(begun)
			select {
			case <-unblock:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		return confirmUserSlotBatch(items), nil
	}}
	s, ctx := newUserSlotBatchFixture(t, cache, 3)
	firstDone := make(chan error, 1)
	go func() {
		result, err := s.AcquireUserSlot(ctx, 42, 50)
		if result != nil && result.Acquired {
			result.ReleaseFunc()
		}
		firstDone <- err
	}()
	awaitUserSlotBatch(t, ctx, begun)
	no, err := s.AcquireUserSlot(ctx, 42, 50)
	require.Nil(t, no)
	require.ErrorIs(t, err, ErrUserSlotBatchBusy)
	close(unblock)
	require.NoError(t, awaitUserSlotBatch(t, ctx, firstDone))
	next, err := s.AcquireUserSlot(ctx, 42, 50)
	require.NoError(t, err)
	next.ReleaseFunc()
	require.EqualValues(t, 2, touched.Load(), "timed-out queued caller never gets into the Redis operation")
	require.Zero(t, cache.direct.Load())
}

func TestReservedUserSlotBatchCancellationAndUnknownRedisReply(t *testing.T) {
	for _, tc := range []struct {
		name     string
		storeErr error
		doCancel bool
	}{
		{name: "confirmed_but_caller_gone", doCancel: true},
		{name: "unknown_commit_no_fallback", storeErr: errors.New("connection dropped before Redis reply")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			begun := make(chan string, 1)
			unblock := make(chan struct{})
			reclaimed := make(chan []string, 2)
			var first atomic.Bool
			cache := &reservedUserSlotProbe{
				acquire: func(ctx context.Context, _ int64, items []UserSlotBatchRequest) ([]bool, error) {
					if first.CompareAndSwap(false, true) {
						begun <- items[0].RequestID
						select {
						case <-unblock:
						case <-ctx.Done():
							return nil, ctx.Err()
						}
						// Never trust positive bits returned together with an error.
						return confirmUserSlotBatch(items), tc.storeErr
					}
					return confirmUserSlotBatch(items), nil
				},
				release: func(_ context.Context, _ int64, ids []string) error { reclaimed <- ids; return nil },
			}
			s, ctx := newUserSlotBatchFixture(t, cache, 4)
			caller, cancel := context.WithCancel(ctx)
			defer cancel()
			outcome := make(chan error, 1)
			go func() {
				res, err := s.AcquireUserSlot(caller, 42, 50)
				if res != nil {
					outcome <- errors.New("unexpected slot result")
				} else {
					outcome <- err
				}
			}()
			id := awaitUserSlotBatch(t, ctx, begun)
			if tc.doCancel {
				cancel()
			}
			close(unblock)
			err := awaitUserSlotBatch(t, ctx, outcome)
			if tc.doCancel {
				require.ErrorIs(t, err, context.Canceled)
			} else {
				require.ErrorIs(t, err, tc.storeErr)
			}
			next, err := s.AcquireUserSlot(ctx, 42, 50)
			require.NoError(t, err)
			if tc.doCancel {
				require.Equal(t, []string{id}, awaitUserSlotBatch(t, ctx, reclaimed))
			} else {
				require.Empty(t, reclaimed, "unknown outcomes are never treated as confirmed slots or retried as single calls")
			}
			next.ReleaseFunc()
			require.Zero(t, cache.direct.Load())
		})
	}
}

func TestReservedUserSlotBatchStopJoinsRedisWorker(t *testing.T) {
	begun := make(chan struct{})
	returned := make(chan []string, 2)
	cache := &reservedUserSlotProbe{
		acquire: func(ctx context.Context, _ int64, _ []UserSlotBatchRequest) ([]bool, error) {
			close(begun)
			<-ctx.Done()
			return nil, ctx.Err()
		},
		release: func(_ context.Context, _ int64, ids []string) error { returned <- ids; return nil },
	}
	s, ctx := newUserSlotBatchFixture(t, cache, 4)
	actual := make(chan error, 1)
	go func() { _, err := s.AcquireUserSlot(ctx, 42, 50); actual <- err }()
	awaitUserSlotBatch(t, ctx, begun)
	// Mimic an already accepted release, e.g. a handler whose confirmation
	// wait ended before the worker could process it.
	release := userSlotBatchRelease{id: "done-stream", done: make(chan struct{})}
	s.reservedUserSlots.releases <- release
	s.Stop()
	awaitUserSlotBatch(t, ctx, release.done)
	require.Equal(t, []string{"done-stream"}, awaitUserSlotBatch(t, ctx, returned))
	require.ErrorIs(t, awaitUserSlotBatch(t, ctx, actual), errUserSlotBatchStopped)
	_, err := s.AcquireUserSlot(ctx, 42, 50)
	require.ErrorIs(t, err, errUserSlotBatchStopped)
}
