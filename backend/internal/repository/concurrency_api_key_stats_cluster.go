package repository

import (
	"context"
	"fmt"
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/redisutil"
	"github.com/redis/go-redis/v9"
)

// Only regular API-key statistics move. The live API-key key participates in
// atomic Live lease updates together with account/user keys and must stay put.
func (c *concurrencyCache) shardedAPIKeyStatsKey(id int64) string {
	return redisutil.TaggedKey(c.rdb, "api-key-stats:"+strconv.FormatInt(id, 10), apiKeySlotKey(id))
}

func (c *concurrencyCache) apiKeyStatsWriteKey(id int64) string {
	if c.shardAPIKeyStats {
		return c.shardedAPIKeyStatsKey(id)
	}
	return c.apiKeySlotKey(id)
}

var countLocalAPIKeyStatsScript = redis.NewScript(`
    local now = tonumber(redis.call('TIME')[1])
    local count = redis.call('ZCOUNT', KEYS[1], '(' .. (now - tonumber(ARGV[1])), '+inf')
    if #KEYS == 2 then
        count = count + redis.call('ZCOUNT', KEYS[2], '(' .. (now - tonumber(ARGV[2])), '+inf')
    end
    return count
`)

// Always read old and new layouts in new Cluster binaries. Only one layout
// is written by a process over a request's lifetime, so an enabled Pod and a
// disabled Pod count independently during rollout and rollback. Stats are
// approximate across Redis primaries and are not admission evidence.
func (c *concurrencyCache) getClusterAPIKeyConcurrencyBatch(ctx context.Context, ids []int64) (map[int64]int, error) {
	pipe := c.rdb.Pipeline()
	type counts struct{ shared, sharded *redis.Cmd }
	results := make(map[int64]counts, len(ids))
	for _, id := range ids {
		if _, present := results[id]; present {
			continue
		}
		// Eval, not EvalSha, because a Cluster pipeline cannot repair a
		// NOSCRIPT on a cold primary before the rest of the pipeline runs.
		// Local TIME keeps independent primary clocks out of the count.
		shared := countLocalAPIKeyStatsScript.Eval(ctx, pipe, []string{c.apiKeySlotKey(id), c.liveAPIKeySlotKey(id)}, c.slotTTLSeconds, liveLeaseTTLSeconds)
		shard := countLocalAPIKeyStatsScript.Eval(ctx, pipe, []string{c.shardedAPIKeyStatsKey(id)}, c.slotTTLSeconds)
		results[id] = counts{shared: shared, sharded: shard}
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return nil, fmt.Errorf("read Redis API key slot statistics: %w", err)
	}
	out := make(map[int64]int, len(results))
	for id, count := range results {
		a, err := count.shared.Int()
		if err != nil {
			return nil, err
		}
		b, err := count.sharded.Int()
		if err != nil {
			return nil, err
		}
		out[id] = a + b
	}
	return out, nil
}
