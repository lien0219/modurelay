package repository

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

const maxExpiredInflightCleanupPerAdmission = 128

func billingInflightAggregateKey(userID int64) string {
	return "billing:inflight_total_v2:{" + strconv.FormatInt(userID, 10) + "}"
}

// Reservations keep the legacy decimal amount and expiry keys so a disabled
// rollout can resume using the old algorithm without dropping live holds.
// Aggregate metadata is trusted only once all old writers have drained. All
// three keys share a Redis Cluster slot. The metadata keeps exact integer
// units (10^-8 USD) and a member count, not a cache of the user's balance.
const inflightAggregateLua = `
	local maxUnits = 4503599627370495 -- exact units that also round-trip through the Go USD float

	local function usdUnits(value, roundUp, clamp)
		if not value then return nil end
		local whole, fraction = string.match(value, '^([0-9]+)%.?([0-9]*)$')
		if not whole then return nil end
		whole = string.gsub(whole, '^0+', '')
		if #whole <= 8 then
			local short = string.sub(fraction .. '00000000', 1, 8)
			local units = (tonumber(whole) or 0) * 100000000 + tonumber(short)
			if roundUp and string.find(string.sub(fraction, 9), '[1-9]') then
				units = units + 1
			end
			if units <= maxUnits then return units end
		end
		if clamp then return maxUnits end
		return nil
	end

	local function nowMillis()
		local t = redis.call('TIME')
		return tonumber(t[1]) * 1000 + math.floor(tonumber(t[2]) / 1000)
	end

	local function readAggregate(raw)
		local count = redis.call('ZCARD', KEYS[1])
		if count ~= redis.call('HLEN', KEYS[2]) then return nil end
		if raw then
			local n, amount = string.match(raw, '^([0-9]+):([0-9]+)$')
			local total = tonumber(amount)
			if tonumber(n) ~= count or not total or total < count or total > maxUnits then return nil end
			return count, total
		end
		-- Bounded bootstrap only. A large legacy hot key must be drained, not
		-- scanned here (and certainly not treated as having zero reservations).
		if count > 128 then return nil end
		local values = redis.call('HVALS', KEYS[2])
		local total = 0
		for i = 1, #values do
			local amount = usdUnits(values[i], true, false)
			if not amount or amount < 1 or maxUnits - total < amount then return nil end
			total = total + amount
		end
		return count, total
	end

	local function saveAggregate(count, total, minTTL)
		if count == 0 then return end -- removing the last member deletes the ZSET and HASH
		local ttl = math.max(minTTL, 1, redis.call('PTTL', KEYS[1]), redis.call('PTTL', KEYS[2]))
		redis.call('PEXPIRE', KEYS[1], ttl)
		redis.call('PEXPIRE', KEYS[2], ttl)
		redis.call('SET', KEYS[3], string.format('%.0f:%.0f', count, total), 'PX', ttl)
	end

	local function removeMembers(ids)
		redis.call('ZREM', KEYS[1], unpack(ids))
		redis.call('HDEL', KEYS[2], unpack(ids))
	end

	local function corrupt()
		return redis.error_reply('ERR inflight aggregate unavailable: incompatible, incomplete, or out of range')
	end
`

var reserveInflightBalanceAggregateScript = redis.NewScript(inflightAggregateLua + `
	local id, amountRaw = ARGV[1], ARGV[2]
	local amount = usdUnits(amountRaw, true, false)
	local balance = usdUnits(ARGV[3], false, true)
	if not amount or amount < 1 or not balance then return corrupt() end
	local ttl = tonumber(ARGV[4])
	local now = nowMillis()
	local raw = redis.call('GET', KEYS[3])
	local count, total = readAggregate(raw)
	if not count then return corrupt() end

	local existing = redis.call('HGET', KEYS[2], id)
	local score = tonumber(redis.call('ZSCORE', KEYS[1], id))
	if existing or score then
		local held = usdUnits(existing, true, false)
		if not score or not held or held > total then return corrupt() end
		if score <= now or existing ~= amountRaw then
			return redis.error_reply('ERR inflight reservation request ID is expired or has a different amount')
		end
		return {1, string.format('%.0f', total - held)}
	end

	local expired = redis.call('ZRANGEBYSCORE', KEYS[1], '-inf', now, 'LIMIT', 0, ARGV[6])
	for i = 1, #expired do
		local held = usdUnits(redis.call('HGET', KEYS[2], expired[i]), true, false)
		if not held or held < 1 or held > total then return corrupt() end
		total = total - held
	end
	count = count - #expired
	if total < count or (count == 0 and total ~= 0) then return corrupt() end
	local allowed = (count == 0 and ARGV[5] ~= '1') or balance - total >= amount
	if allowed and maxUnits - total < amount then return corrupt() end

	if #expired > 0 or allowed or not raw then
		-- Redis scripts are isolated but errors do not roll back previous writes.
		-- Invalidate the metadata before mutating either collection.
		redis.call('DEL', KEYS[3])
		if #expired > 0 then removeMembers(expired) end
		if allowed then
			redis.call('ZADD', KEYS[1], now + ttl, id)
			redis.call('HSET', KEYS[2], id, amountRaw)
			saveAggregate(count + 1, total + amount, ttl)
		else
			saveAggregate(count, total, 0)
		end
	end
	return {allowed and 1 or 0, string.format('%.0f', total)}
`)

const inflightAggregateRemoveLua = `
	local function remove(id, raw)
		if not raw then
			removeMembers({id})
			return 1
		end
		local count, total = readAggregate(raw)
		if not count then return corrupt() end
		local score = redis.call('ZSCORE', KEYS[1], id)
		local amount = redis.call('HGET', KEYS[2], id)
		if not score and not amount then return 1 end
		local held = usdUnits(amount, true, false)
		if not score or not held or held < 1 or total - held < count - 1 or (count == 1 and total ~= held) then
			return corrupt()
		end
		redis.call('DEL', KEYS[3])
		removeMembers({id})
		saveAggregate(count - 1, total - held, 0)
		return 1
	end
`

var releaseInflightBalanceAggregateScript = redis.NewScript(inflightAggregateLua + inflightAggregateRemoveLua + `
	return remove(ARGV[1], redis.call('GET', KEYS[3]))
`)

var renewInflightBalanceAggregateScript = redis.NewScript(inflightAggregateLua + inflightAggregateRemoveLua + `
	local id, ttl = ARGV[1], tonumber(ARGV[2])
	local score = tonumber(redis.call('ZSCORE', KEYS[1], id))
	if not score then return 0 end
	local now = nowMillis()
	local raw = redis.call('GET', KEYS[3])
	if score <= now then
		local result = remove(id, raw)
		if result ~= 1 then return result end
		return 0
	end
	local keys = 2
	if raw then
		local count, total = readAggregate(raw)
		local held = usdUnits(redis.call('HGET', KEYS[2], id), true, false)
		if not count or not held or held < 1 or held > total then return corrupt() end
		keys = 3
	end
	redis.call('ZADD', KEYS[1], 'XX', math.max(score, now + ttl), id)
	for i = 1, keys do
		if redis.call('PTTL', KEYS[i]) < ttl then redis.call('PEXPIRE', KEYS[i], ttl) end
	end
	return 1
`)

func (c *billingCache) reserveInflightBalanceAggregate(ctx context.Context, userID int64, requestID string, amount, balance float64, ttl time.Duration, enforceFirst bool) (bool, float64, error) {
	if requestID == "" || math.IsNaN(amount) || math.IsInf(amount, 0) || math.IsNaN(balance) || math.IsInf(balance, 0) {
		return false, 0, fmt.Errorf("invalid inflight reservation input")
	}
	zkey, hkey := billingInflightKeys(userID)
	strict := 0
	if enforceFirst {
		strict = 1
	}
	result, err := reserveInflightBalanceAggregateScript.Run(ctx, c.rdb,
		[]string{zkey, hkey, billingInflightAggregateKey(userID)}, requestID,
		strconv.FormatFloat(amount, 'f', -1, 64), strconv.FormatFloat(math.Max(0, balance), 'f', -1, 64),
		max(1, ttl.Milliseconds()), strict, maxExpiredInflightCleanupPerAdmission,
	).Slice()
	if err != nil {
		return false, 0, err
	}
	if len(result) != 2 {
		return false, 0, fmt.Errorf("invalid inflight aggregate reply length")
	}
	allowed, statusOK := result[0].(int64)
	value, totalOK := result[1].(string)
	units, err := strconv.ParseUint(value, 10, 53)
	if !statusOK || (allowed != 0 && allowed != 1) || !totalOK || err != nil {
		return false, 0, fmt.Errorf("invalid inflight aggregate reply")
	}
	return allowed == 1, float64(units) / 1e8, nil
}
