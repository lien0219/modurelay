package repository

import (
	"context"
	"strconv"

	"github.com/redis/go-redis/v9"
)

// The authoritative removal touches exactly one member. Checking existence
// rather than doing a separate TIME, pruning expired slots/waiters, reading
// counts and rewriting the hint keeps each hot-account release bounded. The
// active index only supplies candidates to the existing background sweeper.
var releaseIndexedConcurrencyMemberScript = redis.NewScript(`
    redis.call('ZREM', KEYS[1], ARGV[1])
    return redis.call('EXISTS', KEYS[2], KEYS[3], KEYS[4])
`)

func (c *concurrencyCache) releaseIndexedConcurrencyMember(ctx context.Context, id int64, memberKey, member string, spec slotIndexSpec) error {
	stillBusy, err := releaseIndexedConcurrencyMemberScript.Run(ctx, c.rdb, []string{
		memberKey, c.clusterKey(spec.slotKey(id)), c.clusterKey(spec.waitKey(id)), c.clusterKey(spec.legacyWaitKey(id)),
	}, member).Int()
	if err != nil {
		return err
	}
	if stillBusy == 0 {
		// The shared hint index can be on another Cluster shard and remains
		// best effort, just as in refreshActiveIndex. No additional write on
		// the hot release path while another regular slot/wait key exists.
		c.removeActiveIndexMembers(ctx, spec.indexKey, []string{strconv.FormatInt(id, 10)})
	}
	return nil
}
