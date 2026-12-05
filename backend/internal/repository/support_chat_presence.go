package repository

import (
	"context"
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

const supportChatPresenceKey = "support-chat:presence:v1"

// Keep active leases and short-lived stop markers in a single Redis key. Active
// scores are positive expiry times; stop scores are negative expiry times.
// Using Redis time and one atomic operation keeps multiple app instances in
// agreement, and a delayed start or renewal cannot undo an explicit pause.
var supportChatPresenceScript = redis.NewScript(`
local key = KEYS[1]
local action = ARGV[1]
local time = redis.call('TIME')
local now = tonumber(time[1]) * 1000 + math.floor(tonumber(time[2]) / 1000)
if action == 'read' then
    return redis.call('ZCOUNT', key, '(' .. now, '+inf') > 0 and 1 or 0
end
local lease = ARGV[2]
local ttl = tonumber(ARGV[3])
redis.call('ZREMRANGEBYSCORE', key, -now, now)
if action == 'stop' then
    redis.call('ZADD', key, -(now + ttl), lease)
    redis.call('PEXPIRE', key, ttl)
    return 0
end
local score = redis.call('ZSCORE', key, lease)
if (score and tonumber(score) < 0) or (action == 'renew' and not score) then
    return 0
end
redis.call('ZADD', key, now + ttl, lease)
redis.call('PEXPIRE', key, ttl)
return 1
`)

type supportChatPresenceStore struct{ redis redis.UniversalClient }

func NewSupportChatPresenceStore(client redis.UniversalClient) service.SupportChatPresenceStore {
	return &supportChatPresenceStore{redis: client}
}

func (s *supportChatPresenceStore) Online(ctx context.Context) (bool, error) {
	return s.run(ctx, "read", "")
}

func (s *supportChatPresenceStore) Update(ctx context.Context, adminID int64, lease uuid.UUID, action service.SupportChatPresenceAction) (bool, error) {
	member := strconv.FormatInt(adminID, 10) + ":" + lease.String()
	return s.run(ctx, string(action), member)
}

func (s *supportChatPresenceStore) run(ctx context.Context, action, member string) (bool, error) {
	n, err := supportChatPresenceScript.Run(ctx, s.redis, []string{supportChatPresenceKey}, action, member, service.SupportChatPresenceLeaseTTL.Milliseconds()).Int()
	return n == 1, err
}
