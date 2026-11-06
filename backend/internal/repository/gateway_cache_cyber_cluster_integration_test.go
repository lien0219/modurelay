//go:build integration

package repository

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"
)

func TestGatewayCacheCyberTranscriptLengthsRealRedisCluster(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	container, err := tcredis.Run(ctx, redisImageTag, testcontainers.WithCmd(
		"redis-server", "--cluster-enabled", "yes", "--cluster-config-file", "nodes.conf",
		"--cluster-node-timeout", "1000", "--appendonly", "no", "--save", "",
	))
	require.NoError(t, err)
	t.Cleanup(func() { _ = container.Terminate(context.Background()) })
	host, err := container.Host(ctx)
	require.NoError(t, err)
	port, err := container.MappedPort(ctx, "6379/tcp")
	require.NoError(t, err)
	address := net.JoinHostPort(host, port.Port())
	node := redis.NewClient(&redis.Options{Addr: address})
	t.Cleanup(func() { _ = node.Close() })
	announceIP := host
	if host == "localhost" {
		announceIP = "127.0.0.1"
	}
	require.NoError(t, node.ConfigSet(ctx, "cluster-announce-ip", announceIP).Err())
	require.NoError(t, node.ConfigSet(ctx, "cluster-announce-port", port.Port()).Err())
	require.NoError(t, node.ClusterAddSlotsRange(ctx, 0, 16383).Err())
	require.Eventually(t, func() bool {
		info, err := node.ClusterInfo(ctx).Result()
		return err == nil && strings.Contains(info, "cluster_state:ok")
	}, 10*time.Second, 50*time.Millisecond)
	client := redis.NewClusterClient(&redis.ClusterOptions{Addrs: []string{address}})
	t.Cleanup(func() { _ = client.Close() })
	store, ok := NewGatewayCache(client).(service.CyberSessionBlockStore)
	require.True(t, ok)
	scopeKey, lengthsKey := cyberSessionScopePrefix+"scope-1", cyberSessionTranscriptLengthsKey(7)
	scopeSlot, err := node.ClusterKeySlot(ctx, scopeKey).Result()
	require.NoError(t, err)
	lengthsSlot, err := node.ClusterKeySlot(ctx, lengthsKey).Result()
	require.NoError(t, err)
	require.NotEqual(t, scopeSlot, lengthsSlot)
	require.ErrorContains(t, node.Eval(ctx, "return 1", []string{scopeKey, lengthsKey}).Err(), "CROSSSLOT",
		"the real cluster must enforce the restriction that this regression exercises")
	t.Logf("real Redis Cluster %s: scope slot=%d, transcript-index slot=%d", redisImageTag, scopeSlot, lengthsSlot)

	require.NoError(t, store.SetCyberSessionBlocked(ctx, service.CyberSessionBlock{
		APIKeyID: 7, ScopeKey: "scope-1", Keys: []string{"block-1"}, TranscriptLengths: []int{3},
	}, time.Minute))
	require.Equal(t, "2", node.Get(ctx, scopeKey).Val(), "fresh scopes use the indexed format")
	lengths, err := store.CyberSessionTranscriptLengths(ctx, 7, "scope-1")
	require.NoError(t, err)
	require.Equal(t, []int{3}, lengths)
	matched, err := store.FindCyberSessionBlocked(ctx, []string{"missing", "block-1"})
	require.NoError(t, err)
	require.Equal(t, "block-1", matched)
	for _, key := range []string{scopeKey, lengthsKey} {
		ttl, err := node.PTTL(ctx, key).Result()
		require.NoError(t, err)
		require.Positive(t, ttl)
	}
	require.NoError(t, node.PExpire(ctx, scopeKey, time.Millisecond).Err())
	require.Eventually(t, func() bool { return node.Exists(ctx, scopeKey).Val() == 0 }, time.Second, 10*time.Millisecond)
	lengths, err = store.CyberSessionTranscriptLengths(ctx, 7, "scope-1")
	require.NoError(t, err)
	require.Empty(t, lengths, "an expired source must hide the remaining transcript index")

	legacyScopeKey := cyberSessionScopePrefix + "legacy-scope"
	require.NoError(t, node.Set(ctx, legacyScopeKey, "1", time.Second).Err())
	require.NoError(t, node.Set(ctx, cyberSessionBlockPrefix+"legacy-block", "1", time.Minute).Err())
	lengths, err = store.CyberSessionTranscriptLengths(ctx, 9, "legacy-scope")
	require.NoError(t, err)
	require.Equal(t, []int{0}, lengths, "pre-upgrade scopes request the exact legacy lookup")
	require.NoError(t, store.SetCyberSessionBlocked(ctx, service.CyberSessionBlock{
		APIKeyID: 9, ScopeKey: "legacy-scope", Keys: []string{"modern-block"}, TranscriptLengths: []int{5},
	}, time.Minute))
	require.Equal(t, "1", node.Get(ctx, legacyScopeKey).Val(), "modern writes preserve the legacy marker")
	legacyTTL, err := node.PTTL(ctx, legacyScopeKey).Result()
	require.NoError(t, err)
	require.Greater(t, legacyTTL, 30*time.Second, "a preserved legacy scope still refreshes its TTL")
	lengths, err = store.CyberSessionTranscriptLengths(ctx, 9, "legacy-scope")
	require.NoError(t, err)
	require.ElementsMatch(t, []int{0, 5}, lengths, "mixed old and indexed bans keep both lookup paths")
	matched, err = store.FindCyberSessionBlocked(ctx, []string{"missing", "legacy-block"})
	require.NoError(t, err)
	require.Equal(t, "legacy-block", matched)

	require.NoError(t, node.Set(ctx, cyberSessionTranscriptLengthsKey(8), "invalid-index", time.Minute).Err())
	require.Error(t, store.SetCyberSessionBlocked(ctx, service.CyberSessionBlock{
		APIKeyID: 8, ScopeKey: "failed-scope", Keys: []string{"block-2"}, TranscriptLengths: []int{3},
	}, time.Minute))
	require.Zero(t, node.Exists(ctx, cyberSessionScopePrefix+"failed-scope").Val(),
		"a failed transcript-index write must not activate the source scope")
}
