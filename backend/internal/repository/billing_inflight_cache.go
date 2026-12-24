package repository

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/redis/go-redis/v9"
	"github.com/shopspring/decimal"
)

// 余额在途预留：
//   - billing:inflight:{uid}      ZSET  member=requestID score=过期时间(ms)
//   - billing:inflight_amt:{uid}  HASH  field=requestID value=预留金额(USD)
//
// 两个 key 使用同一 hash tag，保证 Redis Cluster 下 Lua 可同时访问。
const (
	billingInflightKeyPrefix    = "billing:inflight:"
	billingInflightAmtKeyPrefix = "billing:inflight_amt:"
)

func billingInflightKeys(userID int64) (string, string) {
	return fmt.Sprintf("%s{%d}", billingInflightKeyPrefix, userID),
		fmt.Sprintf("%s{%d}", billingInflightAmtKeyPrefix, userID)
}

// 订阅 / API Key 维度在途预留（确定金额费用）：
//   - billing:inflight_scope:{scope}      ZSET  member=requestID score=过期时间(ms)
//   - billing:inflight_scope_amt:{scope}  HASH  field=requestID value=预留金额(USD)
//
// 过期清理与释放语义与余额维度相同，不续期。
const (
	billingInflightScopeKeyPrefix    = "billing:inflight_scope:"
	billingInflightScopeAmtKeyPrefix = "billing:inflight_scope_amt:"
)

func billingInflightScopeKeys(scope string) (string, string) {
	return billingInflightScopeKeyPrefix + "{" + scope + "}", billingInflightScopeAmtKeyPrefix + "{" + scope + "}"
}

var (
	// KEYS: [1]=zset [2]=hash [3]=optional aggregate metadata
	// ARGV: [1]=now_ms [2]=expire_at_ms [3]=member [4]=amount [5]=balance [6]=key_ttl_ms [7]=enforce_first
	// 返回 {allowed, inflight_sum(string), inflight_count}
	// 规则：先清理已过期成员；若无在途预留则直接放行（与旧行为一致，外层已校验余额 > 阈值）；
	// 否则要求 balance - sum(在途) >= amount。放行时登记预留。
	reserveInflightBalanceScript = redis.NewScript(`
		-- A legacy mutation cannot leave an aggregate for a later opt-in reader.
		redis.call('DEL', KEYS[3])
		local now = tonumber(ARGV[1])
		local expired = redis.call('ZRANGEBYSCORE', KEYS[1], '-inf', now)
		if #expired > 0 then
			redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', now)
			redis.call('HDEL', KEYS[2], unpack(expired))
		end
		local vals = redis.call('HVALS', KEYS[2])
		local sum = 0
		for i = 1, #vals do
			sum = sum + (tonumber(vals[i]) or 0)
		end
		local count = redis.call('ZCARD', KEYS[1])
		local amount = tonumber(ARGV[4])
		local balance = tonumber(ARGV[5])
		if (count > 0 or ARGV[7] == "1") and (balance - sum) < amount then
			return {0, tostring(sum), count}
		end
		redis.call('ZADD', KEYS[1], tonumber(ARGV[2]), ARGV[3])
		redis.call('HSET', KEYS[2], ARGV[3], ARGV[4])
		redis.call('PEXPIRE', KEYS[1], ARGV[6])
		redis.call('PEXPIRE', KEYS[2], ARGV[6])
		return {1, tostring(sum), count}
	`)

	releaseInflightBalanceScript = redis.NewScript(`
		redis.call('ZREM', KEYS[1], ARGV[1])
		redis.call('HDEL', KEYS[2], ARGV[1])
		return 1
	`)

	// KEYS: [1]=zset [2]=hash
	// ARGV: [1]=now_ms [2]=expire_at_ms [3]=member [4]=amount [5]=key_ttl_ms
	// 先清理已过期成员，再登记本次预留；返回登记前其他在途预留的合计（string），是否放行由调用方按权威用量判定。
	reserveInflightScopeScript = redis.NewScript(`
		local now = tonumber(ARGV[1])
		local expired = redis.call('ZRANGEBYSCORE', KEYS[1], '-inf', now)
		if #expired > 0 then
			redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', now)
			redis.call('HDEL', KEYS[2], unpack(expired))
		end
		local vals = redis.call('HVALS', KEYS[2])
		local sum = 0
		for i = 1, #vals do
			sum = sum + (tonumber(vals[i]) or 0)
		end
		redis.call('ZADD', KEYS[1], tonumber(ARGV[2]), ARGV[3])
		redis.call('HSET', KEYS[2], ARGV[3], ARGV[4])
		redis.call('PEXPIRE', KEYS[1], ARGV[5])
		redis.call('PEXPIRE', KEYS[2], ARGV[5])
		return tostring(sum)
	`)
)

// ReserveInflightBalance 实现 service.InflightBalanceReservationCache。
func (c *billingCache) ReserveInflightBalance(ctx context.Context, userID int64, requestID string, amount, balance float64, ttl time.Duration, policy service.InflightBalanceReservationPolicy) (bool, float64, error) {
	if policy.AggregateCounter {
		return c.reserveInflightBalanceAggregate(ctx, userID, requestID, amount, balance, ttl, policy.EnforceFirst)
	}
	zkey, hkey := billingInflightKeys(userID)
	enforceFirst := 0
	if policy.EnforceFirst {
		enforceFirst = 1
	}
	now := time.Now().UnixMilli()
	ttlMs := ttl.Milliseconds()
	if ttlMs <= 0 {
		ttlMs = 1
	}
	res, err := reserveInflightBalanceScript.Run(ctx, c.rdb, []string{zkey, hkey, billingInflightAggregateKey(userID)},
		now,
		now+ttlMs,
		requestID,
		strconv.FormatFloat(amount, 'f', -1, 64),
		strconv.FormatFloat(balance, 'f', -1, 64),
		ttlMs,
		enforceFirst,
	).Slice()
	if err != nil {
		return false, 0, err
	}
	if len(res) != 3 {
		return false, 0, fmt.Errorf("invalid legacy inflight reservation reply length")
	}
	allowed, statusOK := res[0].(int64)
	value, totalOK := res[1].(string)
	sum, err := strconv.ParseFloat(value, 64)
	if !statusOK || (allowed != 0 && allowed != 1) || !totalOK || err != nil || math.IsNaN(sum) || math.IsInf(sum, 0) || sum < 0 {
		return false, 0, fmt.Errorf("invalid legacy inflight reservation reply")
	}
	return allowed == 1, sum, nil
}

// ReleaseInflightBalance 实现 service.InflightBalanceReservationCache。
func (c *billingCache) ReleaseInflightBalance(ctx context.Context, userID int64, requestID string) error {
	zkey, hkey := billingInflightKeys(userID)
	return releaseInflightBalanceAggregateScript.Run(ctx, c.rdb, []string{zkey, hkey, billingInflightAggregateKey(userID)}, requestID).Err()
}

// RenewInflightBalance 实现 service.InflightBalanceReservationRenewer。
func (c *billingCache) RenewInflightBalance(ctx context.Context, userID int64, requestID string, ttl time.Duration) (bool, error) {
	zkey, hkey := billingInflightKeys(userID)
	ttlMs := ttl.Milliseconds()
	if ttlMs <= 0 {
		ttlMs = 1
	}
	n, err := renewInflightBalanceAggregateScript.Run(ctx, c.rdb, []string{zkey, hkey, billingInflightAggregateKey(userID)}, requestID, ttlMs).Int64()
	if err != nil {
		return false, err
	}
	return n == 1, nil
}

// ReserveInflightScope 实现 service.InflightScopeReservationCache。
func (c *billingCache) ReserveInflightScope(ctx context.Context, scope, requestID string, amount float64, ttl time.Duration) (float64, error) {
	zkey, hkey := billingInflightScopeKeys(scope)
	now := time.Now().UnixMilli()
	ttlMs := ttl.Milliseconds()
	if ttlMs <= 0 {
		ttlMs = 1
	}
	res, err := reserveInflightScopeScript.Run(ctx, c.rdb, []string{zkey, hkey},
		now,
		now+ttlMs,
		requestID,
		strconv.FormatFloat(amount, 'f', -1, 64),
		ttlMs,
	).Text()
	if err != nil {
		return 0, err
	}
	return strconv.ParseFloat(res, 64)
}

// ReleaseInflightScope 实现 service.InflightScopeReservationCache。
func (c *billingCache) ReleaseInflightScope(ctx context.Context, scope, requestID string) error {
	zkey, hkey := billingInflightScopeKeys(scope)
	return releaseInflightBalanceScript.Run(ctx, c.rdb, []string{zkey, hkey}, requestID).Err()
}

var (
	_ service.InflightBalanceReservationCache   = (*billingCache)(nil)
	_ service.InflightBalanceReservationRenewer = (*billingCache)(nil)
	_ service.InflightScopeReservationCache     = (*billingCache)(nil)
)

// A bounded read-only Redis snapshot. Do not enumerate all users, mutate TTLs,
// count expired members, or silently report zero on inconsistent pairs.
var readInflightHoldsScript = redis.NewScript(`
    local size=redis.call('ZCARD',KEYS[1])
    if size>4096 or size~=redis.call('HLEN',KEYS[2]) then return redis.error_reply('unavailable hold snapshot') end
    local rows=redis.call('ZRANGE',KEYS[1],0,-1,'WITHSCORES')
    local result={}
    for i=1,#rows,2 do
        local amount=redis.call('HGET',KEYS[2],rows[i])
        if not amount then return redis.error_reply('inconsistent hold snapshot') end
        if tonumber(rows[i+1])>tonumber(ARGV[1]) then
            table.insert(result,rows[i]);table.insert(result,rows[i+1]);table.insert(result,amount)
        end
    end
    return result`)

func (c *billingCache) ReadInflightHolds(ctx context.Context, uid int64, offset, limit int) (*service.BalanceHoldPage, error) {
	z, h := billingInflightKeys(uid)
	data, err := readInflightHoldsScript.Run(ctx, c.rdb, []string{z, h}, time.Now().UnixMilli()).StringSlice()
	if err != nil {
		return nil, err
	}
	if len(data)%3 != 0 {
		return nil, fmt.Errorf("malformed hold snapshot")
	}
	page := &service.BalanceHoldPage{Mode: "redis", Items: []service.BalanceHoldReview{}, Count: int64(len(data) / 3), More: len(data)/3 > offset+limit}
	total := decimal.Zero
	for i := 0; i < len(data); i += 3 {
		raw, parseErr := strconv.ParseFloat(data[i+2], 64)
		if parseErr != nil || raw <= 0 || math.IsInf(raw, 0) || math.IsNaN(raw) {
			return nil, fmt.Errorf("invalid hold amount")
		}
		cost := decimal.NewFromFloat(raw)
		total = total.Add(cost)
		if i/3 < offset || i/3 >= offset+limit {
			continue
		}
		ms, err := strconv.ParseInt(data[i+1], 10, 64)
		if err != nil {
			return nil, err
		}
		expires := time.UnixMilli(ms).UTC()
		page.Items = append(page.Items, service.BalanceHoldReview{ReservationID: data[i], AmountUSD: cost.StringFixed(8), ExpiresAt: &expires, Disposition: "redis"})
	}
	page.Reserved = total.StringFixed(8)
	return page, nil
}
