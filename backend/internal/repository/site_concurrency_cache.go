package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/redis/go-redis/v9"
)

// Hash tags keep all keys in one slot when deployed on Redis Cluster. Node
// membership uses Redis TIME rather than potentially skewed application clocks.
const siteConcurrencyMembers = "{site-concurrency}:members"
const siteConcurrencyCounts = "{site-concurrency}:counts"
const siteConcurrencyDisplay = "{site-concurrency}:display"

type siteConcurrencyCache struct{ client redis.UniversalClient }

func NewSiteConcurrencyCache(client redis.UniversalClient) service.SiteConcurrencyCache {
	return &siteConcurrencyCache{client: client}
}

var siteConcurrencyPublish = redis.NewScript(`
local t = redis.call('TIME')
local now = tonumber(t[1])
local stale = redis.call('ZRANGEBYSCORE', KEYS[1], '-inf', now - 10)
for _, id in ipairs(stale) do redis.call('HDEL', KEYS[2], id) end
redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', now - 10)
redis.call('ZADD', KEYS[1], now, ARGV[1])
redis.call('HSET', KEYS[2], ARGV[1], ARGV[2])
redis.call('EXPIRE', KEYS[1], 30)
redis.call('EXPIRE', KEYS[2], 30)
return 1
`)
var siteConcurrencyActual = redis.NewScript(`
local t = redis.call('TIME')
local now = tonumber(t[1])
local stale = redis.call('ZRANGEBYSCORE', KEYS[1], '-inf', now - 10)
for _, id in ipairs(stale) do redis.call('HDEL', KEYS[2], id) end
redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', now - 10)
local ids = redis.call('ZRANGE', KEYS[1], 0, -1)
if #ids == 0 then return -1 end
local total = 0
for _, id in ipairs(ids) do
 local value = redis.call('HGET', KEYS[2], id)
 if not value then return -1 end
 local count = tonumber(value)
 if not count or count < 0 then return -1 end
 total = total + count
end
return total
`)
var siteConcurrencyRemove = redis.NewScript(`
redis.call('ZREM', KEYS[1], ARGV[1])
redis.call('HDEL', KEYS[2], ARGV[1])
return 1
`)
var siteConcurrencyCAS = redis.NewScript(`
local current = redis.call('GET', KEYS[1]) or ''
if current ~= ARGV[1] then return 0 end
redis.call('SET', KEYS[1], ARGV[2], 'EX', 86400)
return 1
`)

func (c *siteConcurrencyCache) Publish(ctx context.Context, id string, count int64) error {
	if c.client == nil {
		return fmt.Errorf("site concurrency cache unavailable")
	}
	if id == "" || count < 0 {
		return fmt.Errorf("invalid concurrency heartbeat")
	}
	return siteConcurrencyPublish.Run(ctx, c.client, []string{siteConcurrencyMembers, siteConcurrencyCounts}, id, count).Err()
}
func (c *siteConcurrencyCache) Remove(ctx context.Context, id string) error {
	if c.client == nil {
		return fmt.Errorf("site concurrency cache unavailable")
	}
	return siteConcurrencyRemove.Run(ctx, c.client, []string{siteConcurrencyMembers, siteConcurrencyCounts}, id).Err()
}
func (c *siteConcurrencyCache) Actual(ctx context.Context) (int64, error) {
	if c.client == nil {
		return 0, fmt.Errorf("site concurrency cache unavailable")
	}
	count, err := siteConcurrencyActual.Run(ctx, c.client, []string{siteConcurrencyMembers, siteConcurrencyCounts}).Int64()
	if err != nil {
		return 0, err
	}
	if count < 0 {
		return 0, fmt.Errorf("no healthy concurrency reporters")
	}
	return count, nil
}
func (c *siteConcurrencyCache) Load(ctx context.Context) (string, error) {
	if c.client == nil {
		return "", fmt.Errorf("site concurrency cache unavailable")
	}
	value, err := c.client.Get(ctx, siteConcurrencyDisplay).Result()
	if errors.Is(err, redis.Nil) {
		return "", nil
	}
	return value, err
}
func (c *siteConcurrencyCache) CompareAndSwap(ctx context.Context, old, next string) (bool, error) {
	if c.client == nil {
		return false, fmt.Errorf("site concurrency cache unavailable")
	}
	result, err := siteConcurrencyCAS.Run(ctx, c.client, []string{siteConcurrencyDisplay}, old, next).Int()
	return result == 1, err
}
