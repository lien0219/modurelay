package repository

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/alicebob/miniredis/v2"
	miniserver "github.com/alicebob/miniredis/v2/server"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

type cyberRedisCommandHook struct {
	mu            sync.Mutex
	mgetKeyCounts []int
	setBatchSizes []int
}

func (h *cyberRedisCommandHook) DialHook(next redis.DialHook) redis.DialHook { return next }

func (h *cyberRedisCommandHook) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		if cmd.Name() == "mget" {
			h.mu.Lock()
			h.mgetKeyCounts = append(h.mgetKeyCounts, len(cmd.Args())-1)
			h.mu.Unlock()
		}
		return next(ctx, cmd)
	}
}

func (h *cyberRedisCommandHook) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return func(ctx context.Context, cmds []redis.Cmder) error {
		setCount := 0
		for _, cmd := range cmds {
			if cmd.Name() == "set" {
				setCount++
			}
		}
		if setCount > 0 {
			h.mu.Lock()
			h.setBatchSizes = append(h.setBatchSizes, setCount)
			h.mu.Unlock()
		}
		return next(ctx, cmds)
	}
}

func TestGatewayCacheCyberBlockWritesScopeLengthsAndExactKeysTogether(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	store, ok := NewGatewayCache(client).(service.CyberSessionBlockStore)
	require.True(t, ok)

	ctx := context.Background()
	lengths, err := store.CyberSessionTranscriptLengths(ctx, 7, "scope-1")
	require.NoError(t, err)
	require.Empty(t, lengths)

	require.NoError(t, store.SetCyberSessionBlocked(ctx, service.CyberSessionBlock{
		APIKeyID: 7, ScopeKey: "scope-1", Keys: []string{"block-1", "block-2"}, TranscriptLengths: []int{3, 2},
	}, time.Minute))
	require.NoError(t, store.SetCyberSessionBlocked(ctx, service.CyberSessionBlock{
		APIKeyID: 7, ScopeKey: "scope-2", Keys: []string{"block-3"}, TranscriptLengths: []int{3, 40},
	}, time.Minute))
	lengths, err = store.CyberSessionTranscriptLengths(ctx, 7, "scope-1")
	require.NoError(t, err)
	require.ElementsMatch(t, []int{2, 3, 40}, lengths, "lengths are indexed per API key, like the block keys")
	lengths, err = store.CyberSessionTranscriptLengths(ctx, 7, "inactive-scope")
	require.NoError(t, err)
	require.Empty(t, lengths)
	lengths, err = store.CyberSessionTranscriptLengths(ctx, 8, "scope-1")
	require.NoError(t, err)
	require.Empty(t, lengths)

	matched, err := store.FindCyberSessionBlocked(ctx, []string{"missing", "block-1", "block-2"})
	require.NoError(t, err)
	require.Equal(t, "block-1", matched)
	require.Greater(t, server.TTL(cyberSessionScopePrefix+"scope-1"), time.Duration(0))
	require.Greater(t, server.TTL(cyberSessionTranscriptLengthsKey(7)), time.Duration(0))
	require.Equal(t, server.TTL(cyberSessionBlockPrefix+"block-1"), server.TTL(cyberSessionBlockPrefix+"block-2"))
}

func TestGatewayCacheCyberBlockWithoutScopeSkipsTranscriptIndex(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	store, ok := NewGatewayCache(client).(service.CyberSessionBlockStore)
	require.True(t, ok)

	ctx := context.Background()
	require.NoError(t, store.SetCyberSessionBlocked(ctx, service.CyberSessionBlock{APIKeyID: 7, Keys: []string{"explicit"}, TranscriptLengths: []int{3}}, time.Minute))
	require.False(t, server.Exists(cyberSessionTranscriptLengthsKey(7)))
	matched, err := store.FindCyberSessionBlocked(ctx, []string{"explicit"})
	require.NoError(t, err)
	require.Equal(t, "explicit", matched)
}

func TestGatewayCacheCyberLegacyScopePreservesFallbackAcrossModernWrites(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	store, ok := NewGatewayCache(client).(service.CyberSessionBlockStore)
	require.True(t, ok)
	ctx := context.Background()
	scopeKey := cyberSessionScopePrefix + "legacy-scope"
	require.NoError(t, client.Set(ctx, scopeKey, "1", time.Minute).Err())
	lengths, err := store.CyberSessionTranscriptLengths(ctx, 7, "legacy-scope")
	require.NoError(t, err)
	require.Equal(t, []int{0}, lengths, "pre-upgrade exact blocks have no transcript-length index")

	require.NoError(t, store.SetCyberSessionBlocked(ctx, service.CyberSessionBlock{
		APIKeyID: 7, ScopeKey: "legacy-scope", Keys: []string{"modern-block"}, TranscriptLengths: []int{3},
	}, 2*time.Minute))
	require.Equal(t, "1", client.Get(ctx, scopeKey).Val(), "new writes cannot erase the legacy marker")
	require.Equal(t, 2*time.Minute, server.TTL(scopeKey))
	lengths, err = store.CyberSessionTranscriptLengths(ctx, 7, "legacy-scope")
	require.NoError(t, err)
	require.ElementsMatch(t, []int{0, 3}, lengths, "mixed old and new blocks still require exact legacy lookup")

	require.NoError(t, store.SetCyberSessionBlocked(ctx, service.CyberSessionBlock{
		APIKeyID: 7, ScopeKey: "modern-scope", Keys: []string{"modern-block-2"}, TranscriptLengths: []int{5},
	}, time.Minute))
	require.Equal(t, "2", client.Get(ctx, cyberSessionScopePrefix+"modern-scope").Val())
	lengths, err = store.CyberSessionTranscriptLengths(ctx, 7, "modern-scope")
	require.NoError(t, err)
	require.ElementsMatch(t, []int{3, 5}, lengths, "modern scopes use only the bounded length index")
	server.FastForward(3 * time.Minute)
	lengths, err = store.CyberSessionTranscriptLengths(ctx, 7, "legacy-scope")
	require.NoError(t, err)
	require.Empty(t, lengths, "inactive legacy scopes must not request a fallback scan")
}

func TestGatewayCacheCyberTranscriptLengthsAcrossClusterSlots(t *testing.T) {
	first, second := miniredis.RunT(t), miniredis.RunT(t)
	// Miniredis does not enforce slots. These two nodes reject the multi-key
	// scripts used here: scope-1 hashes to slot 2591, while the key-7 index
	// hashes to slot 3474. The real ClusterClient routes them to separate nodes.
	for _, node := range []*miniredis.Miniredis{first, second} {
		node.Server().SetPreHook(func(peer *miniserver.Peer, command string, args ...string) bool {
			if (strings.EqualFold(command, "EVAL") || strings.EqualFold(command, "EVALSHA")) && len(args) > 1 {
				if keyCount, err := strconv.Atoi(args[1]); err == nil && keyCount > 1 {
					peer.WriteError("CROSSSLOT Keys in request don't hash to the same slot")
					return true
				}
			}
			return false
		})
	}
	client := redis.NewClusterClient(&redis.ClusterOptions{
		Addrs: []string{first.Addr(), second.Addr()},
		ClusterSlots: func(context.Context) ([]redis.ClusterSlot, error) {
			return []redis.ClusterSlot{
				{Start: 0, End: 2999, Nodes: []redis.ClusterNode{{Addr: first.Addr()}}},
				{Start: 3000, End: 16383, Nodes: []redis.ClusterNode{{Addr: second.Addr()}}},
			}, nil
		},
	})
	t.Cleanup(func() { _ = client.Close() })
	store, ok := NewGatewayCache(client).(service.CyberSessionBlockStore)
	require.True(t, ok)
	ctx := context.Background()
	t.Run("write activates scope after index and exact blocks", func(t *testing.T) {
		require.NoError(t, store.SetCyberSessionBlocked(ctx, service.CyberSessionBlock{
			APIKeyID: 7, ScopeKey: "scope-1", Keys: []string{"block-1"}, TranscriptLengths: []int{3},
		}, time.Minute))
		require.Equal(t, time.Minute, first.TTL(cyberSessionScopePrefix+"scope-1"))
		require.Equal(t, time.Minute, second.TTL(cyberSessionTranscriptLengthsKey(7)))
		matched, err := store.FindCyberSessionBlocked(ctx, []string{"missing", "block-1"})
		require.NoError(t, err)
		require.Equal(t, "block-1", matched)
	})
	t.Run("lookup gates cross-slot index on source scope", func(t *testing.T) {
		// Seed independently so a broken writer cannot mask a broken reader.
		require.NoError(t, client.Set(ctx, cyberSessionScopePrefix+"scope-1", "2", time.Minute).Err())
		require.NoError(t, client.SAdd(ctx, cyberSessionTranscriptLengthsKey(7), 3).Err())
		lengths, err := store.CyberSessionTranscriptLengths(ctx, 7, "scope-1")
		require.NoError(t, err, "a transcript index and its source scope can live on different cluster nodes")
		require.Equal(t, []int{3}, lengths)

		first.FastForward(2 * time.Minute)
		lengths, err = store.CyberSessionTranscriptLengths(ctx, 7, "scope-1")
		require.NoError(t, err)
		require.Empty(t, lengths, "an expired source scope must hide a still-live transcript index")
	})
	t.Run("legacy marker survives modern writes across slots", func(t *testing.T) {
		require.NoError(t, client.Set(ctx, cyberSessionScopePrefix+"scope-1", "1", time.Minute).Err())
		require.NoError(t, store.SetCyberSessionBlocked(ctx, service.CyberSessionBlock{
			APIKeyID: 7, ScopeKey: "scope-1", Keys: []string{"block-2"}, TranscriptLengths: []int{5},
		}, time.Minute))
		require.Equal(t, "1", client.Get(ctx, cyberSessionScopePrefix+"scope-1").Val())
		lengths, err := store.CyberSessionTranscriptLengths(ctx, 7, "scope-1")
		require.NoError(t, err)
		require.ElementsMatch(t, []int{0, 3, 5}, lengths)
	})
}

func TestGatewayCacheCyberBlockCommandsAreBoundedAndLookupShortCircuits(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	hook := &cyberRedisCommandHook{}
	client.AddHook(hook)
	store, ok := NewGatewayCache(client).(service.CyberSessionBlockStore)
	require.True(t, ok)

	keys := make([]string, cyberSessionRedisCommandMaxKeys*2+44)
	for i := range keys {
		keys[i] = "block-" + strconv.Itoa(i)
	}
	ctx := context.Background()
	require.NoError(t, store.SetCyberSessionBlocked(ctx, service.CyberSessionBlock{APIKeyID: 7, ScopeKey: "large-scope", Keys: keys}, time.Minute))
	// Exact blocks in bounded batches, then the scope activation transaction.
	require.Equal(t, []int{cyberSessionRedisCommandMaxKeys, cyberSessionRedisCommandMaxKeys, 44, 1}, hook.setBatchSizes)

	lookup := make([]string, len(keys))
	for i := range lookup {
		lookup[i] = "missing-" + strconv.Itoa(i)
	}
	lookup[cyberSessionRedisCommandMaxKeys+3] = keys[cyberSessionRedisCommandMaxKeys+3]
	matched, err := store.FindCyberSessionBlocked(ctx, lookup)
	require.NoError(t, err)
	require.Equal(t, keys[cyberSessionRedisCommandMaxKeys+3], matched)
	require.Equal(t, []int{cyberSessionRedisCommandMaxKeys, cyberSessionRedisCommandMaxKeys}, hook.mgetKeyCounts)
}
