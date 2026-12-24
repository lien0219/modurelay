package repository

import (
	"os"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestLiveRedisHoldPressure(t *testing.T) {
	addr := os.Getenv("MODURELAY_ADAPTIVE_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("requires isolated Redis")
	}
	peer := func() *billingCache {
		c := redis.NewClient(&redis.Options{Addr: addr, DB: 14, MaxRetries: -1})
		t.Cleanup(func() { _ = c.Close() })
		return &billingCache{rdb: c}
	}
	a, b := peer(), peer()
	ctx := t.Context()
	uid := time.Now().UnixNano()
	now := time.Now().UnixMicro()
	observe := func(c *billingCache, id int64, stamp int64, reset bool) []int64 {
		event := service.HoldPressureSample{UserID: id}
		if reset {
			event.Reset = stamp
		} else {
			event.Denials[2] = stamp
		}
		got, err := c.MergeHoldPressure(ctx, []service.HoldPressureSample{event})
		require.NoError(t, err)
		return got
	}
	require.Empty(t, observe(a, uid, now-5, false))
	require.Empty(t, observe(b, uid, now-4, false))
	require.Equal(t, []int64{uid}, observe(a, uid, now-3, false))
	require.Empty(t, observe(b, uid, now-2, false))
	require.Empty(t, observe(b, uid, now, true))
	require.Empty(t, observe(a, uid, now-1, false), "out of order sample predating reset")
	require.Empty(t, observe(a, uid, now+1, false))
	require.Empty(t, observe(b, uid, now+2, false))
	require.Equal(t, []int64{uid}, observe(b, uid, now+3, false))
	require.Empty(t, observe(a, uid+1, now-61_000_000, false))
	require.Empty(t, observe(b, uid+1, now-100, false))
	require.Empty(t, observe(a, uid+1, now, false))
	// Concurrent replicas crossing the threshold can claim it only once.
	var wg sync.WaitGroup
	hits := make(chan int, 2)
	for i, c := range []*billingCache{a, b} {
		wg.Go(func() {
			v, err := c.MergeHoldPressure(ctx, []service.HoldPressureSample{{UserID: uid + 1, Denials: [3]int64{0, 0, now + int64(i+5)}}})
			if err != nil {
				t.Error(err)
			}
			hits <- len(v)
		})
	}
	wg.Wait()
	require.Equal(t, 1, <-hits+<-hits)
}
