package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// One expiring, cluster-slot-local key per wallet. Delivery order can differ
// from event order across gateways: keep a reset watermark, discard older
// events, and deduplicate even if a pipeline is replayed. Use strings in JSON
// to preserve microseconds across Redis Lua's number formatting.
const mergePressureLua = `
local t=redis.call('TIME')
local now=tonumber(t[1])*1000000+tonumber(t[2])
local raw=redis.call('GET',KEYS[1])
local s=raw and cjson.decode(raw) or {reset='0', fired='0', events={}}
local reset=tonumber(ARGV[1])
if reset>now+5000000 then return redis.error_reply('hold pressure clock skew') end
if reset>tonumber(s.reset) then s.reset=ARGV[1] end
local cutoff=math.max(tonumber(s.reset),now-60000000)
local list={}
for id,stamp in pairs(s.events) do
    if tonumber(stamp)<=cutoff then s.events[id]=nil end
end
for i=3,5 do
    local stamp=tonumber(ARGV[i])
    if stamp>now+5000000 then return redis.error_reply('hold pressure clock skew') end
    if stamp>cutoff then s.events[ARGV[2]..':'..i]=ARGV[i] end
end
for id,stamp in pairs(s.events) do table.insert(list,{id=id,stamp=tonumber(stamp)}) end
table.sort(list,function(a,b) return a.stamp>b.stamp end)
for i=4,#list do s.events[list[i].id]=nil end
local fire=0
if #list>=3 and tonumber(s.fired)<=cutoff then
    s.fired=s.events[list[1].id]
    fire=1
end
-- Reset-only watermarks need to survive out-of-order pipeline delivery too.
redis.call('SET',KEYS[1],cjson.encode(s),'EX',65)
return fire`

var mergePressureScript = redis.NewScript(mergePressureLua)

func (c *billingCache) MergeHoldPressure(ctx context.Context, samples []service.HoldPressureSample) ([]int64, error) {
	if c == nil || c.rdb == nil || len(samples) > 4096 {
		return nil, errors.New("invalid hold pressure batch")
	}
	var hits []int64
	for len(samples) > 0 {
		n := min(len(samples), 128)
		part := samples[:n]
		samples = samples[n:]
		nonce := uuid.NewString()
		// EVALSHA minimizes traffic. Only NOSCRIPT responses are replayed
		// with EVAL, using the same event identities.
		for pass := 0; pass < 2 && len(part) > 0; pass++ {
			pipe := c.rdb.Pipeline()
			cmds := make([]*redis.Cmd, len(part))
			for i, s := range part {
				keys := []string{fmt.Sprintf("billing:hold-pressure:{%d}", s.UserID)}
				send := mergePressureScript.EvalSha
				if pass > 0 {
					send = mergePressureScript.Eval
				}
				cmds[i] = send(ctx, pipe, keys, s.Reset, nonce, s.Denials[0], s.Denials[1], s.Denials[2])
			}
			_, _ = pipe.Exec(ctx) // inspect individual results, including cluster redirects
			var retry []service.HoldPressureSample
			var failure error
			for i, cmd := range cmds {
				hit, err := cmd.Int64()
				if err != nil {
					if pass == 0 && strings.HasPrefix(err.Error(), "NOSCRIPT") {
						retry = append(retry, part[i])
						continue
					}
					failure = err
				} else if hit == 1 {
					hits = append(hits, part[i].UserID)
				}
			}
			if failure != nil {
				return hits, failure
			}
			part = retry
		}
	}
	return hits, nil
}
