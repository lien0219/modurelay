package repository

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestGatewayToolProtocolsSharedWithExpiry(t *testing.T) {
	server := miniredis.RunT(t)
	makeCache := func() *gatewayCache {
		client := redis.NewClient(&redis.Options{Addr: server.Addr()})
		t.Cleanup(func() { _ = client.Close() })
		return &gatewayCache{rdb: client}
	}
	ctx := context.Background()
	one, two := makeCache(), makeCache()
	data := map[string]string{"a": "function", "b": "custom"}
	require.NoError(t, one.SaveToolProtocols(ctx, data, time.Minute))
	got, err := two.LoadToolProtocols(ctx, []string{"a", "missing", "b"})
	require.NoError(t, err)
	require.Equal(t, data, got)
	server.FastForward(time.Minute)
	got, err = two.LoadToolProtocols(ctx, []string{"a", "b"})
	require.NoError(t, err)
	require.Empty(t, got)
}
