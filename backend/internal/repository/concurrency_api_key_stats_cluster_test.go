package repository

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestRedisClusterAPIKeyStatsShardKeepsMixedVersionCounts(t *testing.T) {
	rdb := newLocalRedisCluster(t)
	options := *rdb.Options()
	other := redis.NewClusterClient(&options)
	t.Cleanup(func() { _ = other.Close() })
	t.Run("fast_indexed_release", func(t *testing.T) { assertFastIndexedRelease(t, rdb) })
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cfg := &config.Config{Redis: config.RedisConfig{Mode: "cluster", ShardAPIKeyConcurrencyStats: true}}
	cfg.Gateway.ConcurrencySlotTTLMinutes = 1
	shard, ok := ProvideConcurrencyCache(rdb, cfg).(*concurrencyCache)
	require.True(t, ok, "cluster provider must return a concurrency cache")
	cfg.Redis.ShardAPIKeyConcurrencyStats = false
	shared, ok := ProvideConcurrencyCache(other, cfg).(*concurrencyCache)
	require.True(t, ok, "shared-key provider must return a concurrency cache")
	const key, account, user int64 = 741, 742, 743
	sharedHash, err := rdb.ClusterKeySlot(ctx, shared.apiKeyStatsWriteKey(key)).Result()
	require.NoError(t, err)
	liveHash, err := rdb.ClusterKeySlot(ctx, shard.liveAPIKeySlotKey(key)).Result()
	require.NoError(t, err)
	require.Equal(t, sharedHash, liveHash)
	slots := map[int64]bool{}
	for id := key; id < key+24; id++ {
		hash, err := rdb.ClusterKeySlot(ctx, shard.apiKeyStatsWriteKey(id)).Result()
		require.NoError(t, err)
		slots[hash] = true
	}
	require.Greater(t, len(slots), 1, "stats should not share a fixed Cluster slot across keys")
	require.NoError(t, shared.TrackAPIKeySlot(ctx, key, "old-pod"))
	require.NoError(t, shard.TrackAPIKeySlot(ctx, key, "new-pod"))
	require.EqualValues(t, 1, rdb.ZCard(ctx, shared.apiKeyStatsWriteKey(key)).Val(), "new Pod must not write to both layouts")
	require.EqualValues(t, 1, rdb.ZCard(ctx, shard.apiKeyStatsWriteKey(key)).Val())
	live, err := shard.AcquireLiveLease(ctx, account, 1, user, 1, key, "existing-live", false)
	require.NoError(t, err)
	require.True(t, live)
	_, err = rdb.ZAdd(ctx, shard.shardedAPIKeyStatsKey(key), redis.Z{Score: float64(time.Now().Add(-2 * time.Minute).Unix()), Member: "unexpired-key-but-expired-member"}).Result()
	require.NoError(t, err)
	for _, reader := range []*concurrencyCache{shared, shard} {
		counts, err := reader.GetAPIKeyConcurrencyBatch(ctx, []int64{key, key, key + 1})
		require.NoError(t, err)
		require.Equal(t, map[int64]int{key: 3, key + 1: 0}, counts, "new readers see both rollout layouts and Live")
	}
	require.EqualValues(t, 2, rdb.ZCard(ctx, shard.shardedAPIKeyStatsKey(key)).Val(), "display reads do not sweep storage")
	allowed, err := shared.AcquireAccountSlot(ctx, account, 1, "cannot-bypass-live-limit")
	require.NoError(t, err)
	require.False(t, allowed)
	require.NoError(t, shard.ReleaseAPIKeySlot(ctx, key, "new-pod"))
	require.NoError(t, shared.ReleaseAPIKeySlot(ctx, key, "old-pod"))
	remaining, err := shared.GetAPIKeyConcurrencyBatch(ctx, []int64{key})
	require.NoError(t, err)
	require.Equal(t, 1, remaining[key], "stats releases must never touch Live admission")
	require.NoError(t, shared.ReleaseLiveLease(ctx, account, user, key, "existing-live"))
	remaining, err = shard.GetAPIKeyConcurrencyBatch(ctx, []int64{key})
	require.NoError(t, err)
	require.Zero(t, remaining[key])
}
