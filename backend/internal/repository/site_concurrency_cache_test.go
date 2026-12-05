package repository

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestSiteConcurrencyCacheClusterAndExpiredNodes(t *testing.T) {
	server := miniredis.RunT(t)
	server.SetTime(time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC))
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	cache := NewSiteConcurrencyCache(client)
	ctx := context.Background()
	_, err := cache.Actual(ctx)
	require.Error(t, err)
	require.NoError(t, cache.Publish(ctx, "a", 5))
	require.NoError(t, cache.Publish(ctx, "b", 7))
	count, err := cache.Actual(ctx)
	require.NoError(t, err)
	require.Equal(t, int64(12), count)
	require.NoError(t, cache.Publish(ctx, "a", 3))
	count, err = cache.Actual(ctx)
	require.NoError(t, err)
	require.Equal(t, int64(10), count)
	server.SetTime(time.Date(2026, 12, 6, 0, 0, 11, 0, time.UTC))
	require.NoError(t, cache.Publish(ctx, "b", 2))
	count, err = cache.Actual(ctx)
	require.NoError(t, err)
	require.Equal(t, int64(2), count)
	require.NoError(t, cache.Remove(ctx, "b"))
	_, err = cache.Actual(ctx)
	require.Error(t, err)
}
func TestSiteConcurrencyCacheCompareAndSwap(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	defer func() { _ = client.Close() }()
	cache := NewSiteConcurrencyCache(client)
	ctx := context.Background()
	state, err := cache.Load(ctx)
	require.NoError(t, err)
	require.Empty(t, state)
	ok, err := cache.CompareAndSwap(ctx, "", "first")
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = cache.CompareAndSwap(ctx, "", "lost")
	require.NoError(t, err)
	require.False(t, ok)
	state, err = cache.Load(ctx)
	require.NoError(t, err)
	require.Equal(t, "first", state)
	ok, err = cache.CompareAndSwap(ctx, state, "second")
	require.NoError(t, err)
	require.True(t, ok)
}
