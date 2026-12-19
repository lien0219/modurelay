package repository

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestFastIndexedConcurrencyRelease(t *testing.T) {
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	assertFastIndexedRelease(t, client)
}

func assertFastIndexedRelease(t *testing.T, client redis.UniversalClient) {
	t.Helper()
	cfg := &config.Config{Deployment: config.DeploymentConfig{Profile: config.DeploymentProfileCluster}}
	cfg.Gateway.ConcurrencySlotTTLMinutes = 1
	fast, ok := ProvideConcurrencyCache(client, cfg).(*concurrencyCache)
	require.True(t, ok, "cluster provider must return a concurrency cache")
	old, ok := NewConcurrencyCache(client, 1, 60).(*concurrencyCache)
	require.True(t, ok, "legacy provider must return a concurrency cache")
	for i, test := range []struct {
		name        string
		index       slotIndexSpec
		acquire     func(context.Context, int64, int, string) (bool, error)
		release     func(context.Context, int64, string) error
		addWait     func(context.Context, int64, int, string) (bool, error)
		releaseWait func(context.Context, int64, string) error
	}{
		{"account", accountSlotIndex, old.AcquireAccountSlot, fast.ReleaseAccountSlot, old.IncrementAccountWaitCount, fast.DecrementAccountWaitCount},
		{"user", userSlotIndex, old.AcquireUserSlot, fast.ReleaseUserSlot, old.IncrementWaitCount, fast.DecrementWaitCount},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
			defer cancel()
			id := int64(910 + i)
			member := strconv.FormatInt(id, 10)
			slotKey, waitKey := old.clusterKey(test.index.slotKey(id)), old.clusterKey(test.index.waitKey(id))
			ok, err := test.acquire(ctx, id, 2, "peer-active")
			require.NoError(t, err)
			require.True(t, ok)
			ok, err = test.acquire(ctx, id, 2, "done-slot")
			require.NoError(t, err)
			require.True(t, ok)
			ok, err = test.addWait(ctx, id, 1, "peer-waiter")
			require.NoError(t, err)
			require.True(t, ok)
			require.NoError(t, test.release(ctx, id, "done-slot"))
			require.NoError(t, test.release(ctx, id, "done-slot"), "idempotent release from another Pod")
			require.Equal(t, []string{"peer-active"}, client.ZRange(ctx, slotKey, 0, -1).Val())
			_, err = client.ZScore(ctx, test.index.indexKey, member).Result()
			require.NoError(t, err, "do not remove an active peer's hint")
			require.NoError(t, test.release(ctx, id, "peer-active"))
			require.EqualValues(t, 0, client.Exists(ctx, slotKey).Val(), "the released slot is immediately available")
			require.Equal(t, []string{"peer-waiter"}, client.ZRange(ctx, waitKey, 0, -1).Val())
			_, err = client.ZScore(ctx, test.index.indexKey, member).Result()
			require.NoError(t, err, "wait activity still needs the hint")
			// A legacy waiter is not owned by this caller either.
			legacy := old.clusterKey(test.index.legacyWaitKey(id))
			require.NoError(t, client.Set(ctx, legacy, 1, time.Minute).Err())
			require.NoError(t, test.releaseWait(ctx, id, "peer-waiter"))
			require.Equal(t, "1", client.Get(ctx, legacy).Val())
			_, err = client.ZScore(ctx, test.index.indexKey, member).Result()
			require.NoError(t, err)
			require.NoError(t, client.Del(ctx, legacy).Err())
			require.NoError(t, test.releaseWait(ctx, id, "peer-waiter"))
			_, err = client.ZScore(ctx, test.index.indexKey, member).Result()
			require.ErrorIs(t, err, redis.Nil, "last release should not leave idle hints for every user")
		})
	}
}
