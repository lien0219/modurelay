package repository

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

// This checks key identity and revision reuse, not real cross-slot enforcement.
// TestRedisClusterAtomicCaches covers the latter with real Redis servers.
func TestSchedulerCacheIncrementalWritesUseClusterKeys(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClusterClient(&redis.ClusterOptions{
		Addrs: []string{server.Addr()},
		ClusterSlots: func(context.Context) ([]redis.ClusterSlot, error) {
			return []redis.ClusterSlot{{Start: 0, End: 16383, Nodes: []redis.ClusterNode{{Addr: server.Addr()}}}}, nil
		},
	})
	t.Cleanup(func() { _ = client.Close() })
	cache, ok := NewSchedulerCache(client).(*schedulerCache)
	require.True(t, ok)
	ctx := context.Background()
	accounts := []service.Account{{ID: 901, Name: "before", Platform: service.PlatformOpenAI}}
	_, err := cache.writeAccountIDs(ctx, accounts)
	require.NoError(t, err)
	require.True(t, server.Exists(cache.schedulerAccountKey("901")), "writers must use the same tagged key as readers")
	require.False(t, server.Exists(schedulerAccountKey("901")))
	require.True(t, server.Exists(cache.schedulerAccountMetaKey("901")))
	revisionKey := cache.controlKey(schedulerAccountMetaRevisionKeyForPlatform(service.PlatformOpenAI))
	revision, err := server.Get(revisionKey)
	require.NoError(t, err)
	_, err = cache.writeAccountIDs(ctx, accounts)
	require.NoError(t, err)
	unchangedRevision, err := server.Get(revisionKey)
	require.NoError(t, err)
	require.Equal(t, revision, unchangedRevision, "unchanged tagged payloads must skip writes and revision changes")
	accounts[0].Name = "after"
	_, err = cache.writeAccountIDs(ctx, accounts)
	require.NoError(t, err)
	loaded, err := cache.GetAccount(ctx, 901)
	require.NoError(t, err)
	require.Equal(t, "after", loaded.Name)
	require.False(t, server.Exists(schedulerAccountMetaRevisionKeyForPlatform(service.PlatformOpenAI)))
}
