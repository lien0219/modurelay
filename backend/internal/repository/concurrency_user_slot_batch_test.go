package repository

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestUserSlotBatchSharesSingleAndLiveBudget(t *testing.T) {
	mr := miniredis.RunT(t)
	a := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	b := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = a.Close(); _ = b.Close() })
	assertMixedUserSlotBatch(t, a, b)
}

func TestRedisClusterReservedUserSlotBatch(t *testing.T) {
	a := newLocalRedisCluster(t)
	// Independent client simulates a second Pod and exercises redirected
	// traffic. Redis Cluster itself enforces hash slot compatibility.
	options := *a.Options()
	b := redis.NewClusterClient(&options)
	t.Cleanup(func() { _ = b.Close() })
	assertMixedUserSlotBatch(t, a, b)
	assertConcurrentUserSlotBatch(t, a, b)
}

func assertMixedUserSlotBatch(t *testing.T, a, b redis.UniversalClient) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	direct, ok := NewConcurrencyCache(a, 1, 60).(*concurrencyCache)
	require.True(t, ok, "expected a concurrency cache")
	grouping, ok := NewConcurrencyCache(b, 1, 60).(*concurrencyCache)
	require.True(t, ok, "expected a concurrency cache")
	const user, peer, account, key = 841, 842, 17, 19
	accept, err := direct.AcquireUserSlot(ctx, user, 4, "preexisting")
	require.NoError(t, err)
	require.True(t, accept)
	accept, err = direct.AcquireLiveLease(ctx, account, 50, user, 4, key, "live-session", false)
	require.NoError(t, err)
	require.True(t, accept)
	// Slot counts and scores are read from the primary, not process memory.
	now, err := grouping.redisUnixSeconds(ctx)
	require.NoError(t, err)
	require.NoError(t, b.ZAdd(ctx, grouping.userSlotKey(user), redis.Z{Score: float64(now - 61), Member: "expired"}).Err())
	accepted, err := grouping.AcquireUserSlots(ctx, user, []service.UserSlotBatchRequest{
		{RequestID: "too-low-for-first", Limit: 2}, {RequestID: "batched-a", Limit: 4}, {RequestID: "batched-b", Limit: 4}, {RequestID: "would-oversell", Limit: 4},
	})
	require.NoError(t, err)
	require.Equal(t, []bool{false, true, true, false}, accepted)
	// The legacy and Live paths both see the members written by the batch.
	accept, err = direct.AcquireUserSlot(ctx, user, 4, "legacy-over-budget")
	require.NoError(t, err)
	require.False(t, accept)
	accept, err = direct.AcquireLiveLease(ctx, account, 50, user, 4, key, "live-over-budget", false)
	require.NoError(t, err)
	require.False(t, accept)
	accept, err = direct.AcquireUserSlot(ctx, peer, 1, "peer-independent")
	require.NoError(t, err)
	require.True(t, accept)
	// Same-ID retry does not steal another slot; a rejected ID remains
	// rejected even if the first acknowledgement was lost before receipt.
	retried, err := grouping.AcquireUserSlots(ctx, user, []service.UserSlotBatchRequest{
		{RequestID: "batched-a", Limit: 4}, {RequestID: "retry-new-id", Limit: 4},
	})
	require.NoError(t, err)
	require.Equal(t, []bool{true, false}, retried)
	duplicate, err := grouping.AcquireUserSlots(ctx, user, []service.UserSlotBatchRequest{
		{RequestID: "duplicate", Limit: 5}, {RequestID: "duplicate", Limit: 5},
	})
	require.Error(t, err)
	require.Nil(t, duplicate)
	require.EqualValues(t, 3, b.ZCard(ctx, grouping.userSlotKey(user)).Val())
	require.NoError(t, grouping.ReleaseUserSlots(ctx, user, []string{"batched-a", "batched-b", "live-session", "already-gone"}))
	require.NoError(t, grouping.ReleaseUserSlots(ctx, user, []string{"batched-a"}))
	count, err := direct.GetUserConcurrency(ctx, user)
	require.NoError(t, err)
	require.Equal(t, 2, count, "batched release cannot touch Live or unrelated single IDs")
	require.EqualValues(t, 1, a.ZCard(ctx, direct.userSlotKey(peer)).Val())
	require.NoError(t, direct.ReleaseLiveLease(ctx, account, user, key, "live-session"))
	require.NoError(t, direct.ReleaseUserSlot(ctx, user, "preexisting"))
	count, err = grouping.GetUserConcurrency(ctx, user)
	require.NoError(t, err)
	require.Zero(t, count)
}

func TestUserSlotBatchConcurrentClientsCannotOversell(t *testing.T) {
	mr := miniredis.RunT(t)
	a := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	b := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = a.Close(); _ = b.Close() })
	assertConcurrentUserSlotBatch(t, a, b)
}

func assertConcurrentUserSlotBatch(t *testing.T, a, b redis.UniversalClient) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	one, ok := NewConcurrencyCache(a, 1, 60).(*concurrencyCache)
	require.True(t, ok, "expected a concurrency cache")
	two, ok := NewConcurrencyCache(b, 1, 60).(*concurrencyCache)
	require.True(t, ok, "expected a concurrency cache")
	const user, limit, workers = 843, 71, 12
	begin := make(chan struct{})
	failures := make(chan error, workers)
	var total atomic.Int64
	var wg sync.WaitGroup
	for i := range workers {
		wg.Go(func() {
			<-begin
			switch i % 3 {
			case 0:
				for j := range 16 {
					accepted, err := one.AcquireUserSlot(ctx, user, limit, fmt.Sprintf("ordinary-%d-%d", i, j))
					if err != nil {
						failures <- err
						return
					}
					if accepted {
						total.Add(1)
					}
				}
			default:
				reqs := make([]service.UserSlotBatchRequest, service.UserSlotBatchMaxItems)
				for j := range reqs {
					reqs[j] = service.UserSlotBatchRequest{RequestID: fmt.Sprintf("batch-%d-%d", i, j), Limit: limit}
				}
				cache := one
				if i%2 == 0 {
					cache = two
				}
				accepted, err := cache.AcquireUserSlots(ctx, user, reqs)
				if err != nil {
					failures <- err
					return
				}
				for _, okay := range accepted {
					if okay {
						total.Add(1)
					}
				}
			}
		})
	}
	close(begin)
	wg.Wait()
	close(failures)
	for err := range failures {
		require.NoError(t, err)
	}
	require.EqualValues(t, limit, total.Load())
	count, err := two.GetUserConcurrency(ctx, user)
	require.NoError(t, err)
	require.Equal(t, limit, count)
}
