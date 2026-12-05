package service

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/liveusage"
	"github.com/stretchr/testify/require"
)

func TestSiteConcurrencyConfigAndPeak(t *testing.T) {
	c := DefaultSiteConcurrencyConfig()
	require.NoError(t, c.Validate())
	require.False(t, c.Enabled)
	require.Equal(t, 5, c.RefreshIntervalSeconds)
	for _, hour := range []int{18, 23, 0, 1} {
		require.True(t, c.IsPeak(time.Date(2026, 12, 6, hour, 0, 0, 0, time.UTC)))
	}
	for _, hour := range []int{2, 12, 17} {
		require.False(t, c.IsPeak(time.Date(2026, 12, 6, hour, 0, 0, 0, time.UTC)))
	}
	for _, change := range []func(*SiteConcurrencyConfig){
		func(c *SiteConcurrencyConfig) { c.OffPeakMin = -1 },
		func(c *SiteConcurrencyConfig) { c.PeakMin = 2; c.PeakMax = 1 },
		func(c *SiteConcurrencyConfig) { c.PeakMax = 1000000001 },
		func(c *SiteConcurrencyConfig) { c.RefreshIntervalSeconds = 0 },
		func(c *SiteConcurrencyConfig) { c.RefreshIntervalSeconds = 301 },
		func(c *SiteConcurrencyConfig) { c.PeakStart = "24:00" },
		func(c *SiteConcurrencyConfig) { c.PeakStart = c.PeakEnd },
	} {
		invalid := c
		change(&invalid)
		require.Error(t, invalid.Validate())
	}
}

func TestSiteConcurrencyBaseSmoothAndBounded(t *testing.T) {
	c := DefaultSiteConcurrencyConfig()
	c.OffPeakMin = 100
	c.OffPeakMax = 300
	c.PeakMin = 800
	c.PeakMax = 1500
	now := time.Date(2026, 12, 6, 17, 0, 0, 0, time.UTC)
	value := siteConcurrencyNextBase(c, now, nil)
	for i := 0; i < 100; i++ {
		previous := value
		now = now.Add(5 * time.Second)
		value = siteConcurrencyNextBase(c, now, &previous)
		require.GreaterOrEqual(t, value, int64(100))
		require.LessOrEqual(t, value, int64(300))
		require.LessOrEqual(t, absSiteDifference(value, previous), int64(40))
	}
	previous := int64(200)
	now = time.Date(2026, 12, 6, 18, 0, 0, 0, time.UTC)
	next := siteConcurrencyNextBase(c, now, &previous)
	require.Greater(t, next, previous)
	require.Less(t, next, int64(800))
	c.OffPeakMin = 0
	c.OffPeakMax = 0
	c.PeakMin = 0
	c.PeakMax = 0
	require.Zero(t, siteConcurrencyNextBase(c, now, nil))
	require.Zero(t, siteConcurrencyNextBase(c, now, &previous))
}

type siteConcurrencyMemoryCache struct {
	state  string
	actual int64
	err    error
	writes int
}

func (c *siteConcurrencyMemoryCache) Publish(context.Context, string, int64) error { return c.err }
func (c *siteConcurrencyMemoryCache) Remove(context.Context, string) error         { return nil }
func (c *siteConcurrencyMemoryCache) Actual(context.Context) (int64, error)        { return c.actual, c.err }
func (c *siteConcurrencyMemoryCache) Load(context.Context) (string, error)         { return c.state, c.err }
func (c *siteConcurrencyMemoryCache) CompareAndSwap(_ context.Context, old, next string) (bool, error) {
	if c.err != nil {
		return false, c.err
	}
	if c.state != old {
		return false, nil
	}
	c.state = next
	c.writes++
	return true, nil
}

func TestSiteConcurrencySharedSnapshotAndUnavailable(t *testing.T) {
	cache := &siteConcurrencyMemoryCache{actual: 27}
	first := NewSiteConcurrencyRuntime(cache)
	second := NewSiteConcurrencyRuntime(cache)
	c := DefaultSiteConcurrencyConfig()
	c.Enabled = true
	c.OffPeakMin = 860
	c.OffPeakMax = 860
	c.PeakMin = 860
	c.PeakMax = 860
	a, err := first.Snapshot(context.Background(), c)
	require.NoError(t, err)
	require.Equal(t, int64(887), *a.Value)
	cache.actual = 50
	b, err := second.Snapshot(context.Background(), c)
	require.NoError(t, err)
	require.Equal(t, a, b)
	require.Equal(t, 1, cache.writes)
	c.Enabled = false
	hidden, err := first.Snapshot(context.Background(), c)
	require.NoError(t, err)
	require.False(t, hidden.Enabled)
	require.Nil(t, hidden.Value)
	c.Enabled = true
	cache.err = errors.New("redis down")
	_, err = first.Snapshot(context.Background(), c)
	require.Error(t, err)
}

func TestSiteConcurrencyPreviewNeverMutatesLiveState(t *testing.T) {
	cache := &siteConcurrencyMemoryCache{actual: 27}
	r := NewSiteConcurrencyRuntime(cache)
	c := DefaultSiteConcurrencyConfig()
	c.Enabled = true
	_, err := r.Snapshot(context.Background(), c)
	require.NoError(t, err)
	before := cache.state
	c.PeakMin = 1000
	c.PeakMax = 1000
	c.OffPeakMin = 1000
	c.OffPeakMax = 1000
	preview, err := r.Preview(context.Background(), SiteConcurrencyPreviewRequest{Config: c})
	require.NoError(t, err)
	require.Equal(t, int64(1027), *preview.Value)
	require.Equal(t, before, cache.state)
	require.Equal(t, 1, cache.writes)
	cache.err = errors.New("unavailable")
	preview, err = r.Preview(context.Background(), SiteConcurrencyPreviewRequest{Config: c})
	require.NoError(t, err)
	require.False(t, preview.Available)
	require.Nil(t, preview.Actual)
	require.Nil(t, preview.Value)
}

func TestSiteConcurrencySettingsPersistValidateAndInvalidate(t *testing.T) {
	repo := &downstreamBillingProbeSettingRepo{}
	svc := &SettingService{settingRepo: repo}
	ctx := context.Background()
	first, err := svc.runtimeSiteConcurrencyConfig(ctx)
	require.NoError(t, err)
	require.False(t, first.Enabled)
	_, err = svc.runtimeSiteConcurrencyConfig(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, repo.gets)
	first.Enabled = true
	first.Timezone = "client-controlled"
	require.NoError(t, svc.SetSiteConcurrencyConfig(ctx, first))
	second, err := svc.runtimeSiteConcurrencyConfig(ctx)
	require.NoError(t, err)
	require.True(t, second.Enabled)
	require.NotEqual(t, "client-controlled", second.Timezone)
	saved := repo.values[SettingKeySiteConcurrency]
	first.OffPeakMax = -1
	require.Error(t, svc.SetSiteConcurrencyConfig(ctx, first))
	require.Equal(t, saved, repo.values[SettingKeySiteConcurrency])
	repo.values[SettingKeySiteConcurrency] = `{"refresh_interval_seconds":0}`
	_, err = svc.GetSiteConcurrencyConfig(ctx)
	require.Error(t, err)
}

type siteConcurrencyLifecycleCache struct {
	siteConcurrencyMemoryCache
	published atomic.Int64
	calls     atomic.Int64
	removed   atomic.Int64
}

func (c *siteConcurrencyLifecycleCache) Publish(_ context.Context, _ string, count int64) error {
	c.published.Store(count)
	c.calls.Add(1)
	return nil
}
func (c *siteConcurrencyLifecycleCache) Remove(context.Context, string) error {
	c.removed.Add(1)
	return nil
}
func TestSiteConcurrencyRuntimePublishesAndStops(t *testing.T) {
	cache := &siteConcurrencyLifecycleCache{}
	r := NewSiteConcurrencyRuntime(cache)
	r.Start()
	defer r.Stop()
	require.EqualValues(t, 1, cache.calls.Load())
	r.Start()
	require.EqualValues(t, 1, cache.calls.Load())
	ctx, finish := liveusage.WithRequest(context.Background(), &r.counter)
	defer finish()
	liveusage.MarkActive(ctx)
	r.publish(context.Background())
	require.EqualValues(t, 1, cache.published.Load())
	finish()
	r.publish(context.Background())
	require.Zero(t, cache.published.Load())
	r.Stop()
	r.Stop()
	require.EqualValues(t, 1, cache.removed.Load())
	select {
	case <-r.done:
	default:
		t.Fatal("publisher did not stop")
	}
}
