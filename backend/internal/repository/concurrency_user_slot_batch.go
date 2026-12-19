package repository

import (
	"context"
	"errors"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/redis/go-redis/v9"
)

var _ service.UserSlotBatchCache = (*concurrencyCache)(nil)

// Same user and Live keys as single-slot admission. The whole batch is
// serialized with old Pods and Live admission on that Redis primary. No
// permits are kept outside Redis or transferred across user identities.
var acquireUserSlotsScript = redis.NewScript(`
    redis.replicate_commands()
    local key, liveKey = KEYS[1], KEYS[2]
    local ttl, liveTTL = tonumber(ARGV[1]), tonumber(ARGV[2])
    local now = tonumber(redis.call('TIME')[1])
    redis.call('ZREMRANGEBYSCORE', key, '-inf', now - ttl)
    redis.call('ZREMRANGEBYSCORE', liveKey, '-inf', now - liveTTL)
    local count = redis.call('ZCARD', key) + redis.call('ZCARD', liveKey)
    local decisions, additions = {now}, {}
    for i = 3, #ARGV, 2 do
        local limit, id = tonumber(ARGV[i]), ARGV[i+1]
        local exists = redis.call('ZSCORE', key, id) ~= false
        if exists or count < limit then
            if not exists then count = count + 1 end
            additions[#additions+1] = now
            additions[#additions+1] = id
            decisions[#decisions+1] = 1
        else
            decisions[#decisions+1] = 0
        end
    end
    if #additions > 0 then
        redis.call('ZADD', key, unpack(additions))
        redis.call('EXPIRE', key, ttl)
    end
    return decisions
`)

func (c *concurrencyCache) AcquireUserSlots(ctx context.Context, userID int64, requests []service.UserSlotBatchRequest) ([]bool, error) {
	if userID <= 0 || len(requests) == 0 || len(requests) > service.UserSlotBatchMaxItems {
		return nil, errors.New("invalid user slot acquire batch")
	}
	args := make([]any, 0, 2+2*len(requests))
	args = append(args, c.slotTTLSeconds, liveLeaseTTLSeconds)
	seen := make(map[string]struct{}, len(requests))
	for _, r := range requests {
		_, duplicate := seen[r.RequestID]
		if duplicate || r.RequestID == "" || len(r.RequestID) > 128 || r.Limit <= 0 {
			return nil, errors.New("invalid user slot acquire item")
		}
		seen[r.RequestID] = struct{}{}
		args = append(args, r.Limit, r.RequestID)
	}
	raw, err := acquireUserSlotsScript.Run(ctx, c.rdb, []string{c.userSlotKey(userID), c.liveUserSlotKey(userID)}, args...).Result()
	if err != nil {
		return nil, err
	}
	values, ok := raw.([]any)
	if !ok || len(values) != len(requests)+1 {
		return nil, errors.New("incomplete Redis user slot batch response")
	}
	now, err := redisScriptInt64At(values, 0)
	if err != nil || now <= 0 {
		return nil, errors.New("invalid Redis user slot batch timestamp")
	}
	admitted := make([]bool, len(requests))
	var anyAdmitted bool
	for i := range admitted {
		value, err := redisScriptInt64At(values, i+1)
		if err != nil || (value != 0 && value != 1) {
			return nil, errors.New("invalid Redis user slot batch decision")
		}
		admitted[i] = value == 1
		anyAdmitted = anyAdmitted || admitted[i]
	}
	if anyAdmitted {
		// The index is only a best-effort cleanup hint and is not hash-tagged
		// with the slot keys. Never put it in the atomic Cluster script.
		c.touchActiveIndexAt(ctx, userActiveIndexKey, userID, now+int64(c.slotTTLSeconds))
	}
	return admitted, nil
}

func (c *concurrencyCache) ReleaseUserSlots(ctx context.Context, userID int64, requestIDs []string) error {
	if userID <= 0 || len(requestIDs) == 0 || len(requestIDs) > service.UserSlotBatchMaxItems {
		return errors.New("invalid user slot release batch")
	}
	ids := make([]any, 0, len(requestIDs))
	for _, id := range requestIDs {
		if id == "" || len(id) > 128 {
			return errors.New("invalid user slot release ID")
		}
		ids = append(ids, id)
	}
	// Only remove exactly these members. The normal sweeper reconciles the
	// expiring active index, avoiding a second read/write round per release.
	return c.rdb.ZRem(ctx, c.userSlotKey(userID), ids...).Err()
}
