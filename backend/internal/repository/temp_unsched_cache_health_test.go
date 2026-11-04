package repository

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestOpenAIAPIKeyHealthCacheTripsWithinRollingWindow(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	store, ok := NewTempUnschedCache(client).(service.OpenAIAPIKeyHealthCache)
	require.True(t, ok)

	ctx := context.Background()
	for attempt := 1; attempt <= 3; attempt++ {
		count, tripped, err := store.RecordOpenAIAPIKeyHealthFailure(ctx, 42, 1, 3)
		require.NoError(t, err)
		require.EqualValues(t, attempt, count)
		require.Equal(t, attempt == 3, tripped)
	}
}

func TestOpenAIAPIKeyHealthCacheDropsFailuresOutsideRollingWindow(t *testing.T) {
	server := miniredis.RunT(t)
	now := time.Unix(1_700_000_000, 0)
	server.SetTime(now)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	store, ok := NewTempUnschedCache(client).(service.OpenAIAPIKeyHealthCache)
	require.True(t, ok)

	ctx := context.Background()
	count, tripped, err := store.RecordOpenAIAPIKeyHealthFailure(ctx, 42, 1, 3)
	require.NoError(t, err)
	require.EqualValues(t, 1, count)
	require.False(t, tripped)

	server.SetTime(now.Add(61 * time.Second))
	count, tripped, err = store.RecordOpenAIAPIKeyHealthFailure(ctx, 42, 1, 3)
	require.NoError(t, err)
	require.EqualValues(t, 1, count)
	require.False(t, tripped)
}

func testAccountHealthPolicy() service.AccountHealthPolicy {
	return service.AccountHealthPolicy{
		MinimumSamples:      10,
		DegradedScore:       80,
		OpenScore:           45,
		ConsecutiveFailures: 3,
		BaseCooldown:        30 * time.Second,
		MaxCooldown:         10 * time.Minute,
		HalfOpenMaxProbes:   1,
		StateTTL:            24 * time.Hour,
		LocalCacheTTL:       500 * time.Millisecond,
	}
}

// Health is an advisory scheduling signal: a burst of failures cannot park an
// account, and diagnostic severity requires enough observations in the window.
func TestAccountHealthCacheCircuitBreakerLifecycle(t *testing.T) {
	server := miniredis.RunT(t)
	now := time.Unix(1_700_000_000, 0)
	server.SetTime(now)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	store, ok := NewTempUnschedCache(client).(service.AccountHealthCache)
	require.True(t, ok)

	ctx := context.Background()
	policy := testAccountHealthPolicy()
	var snapshot *service.AccountHealthSnapshot
	for attempt := 1; attempt <= policy.ConsecutiveFailures; attempt++ {
		var err error
		snapshot, err = store.Record(ctx, service.AccountHealthEvent{
			AccountID:     77,
			FailureReason: "upstream_http_502",
		}, policy)
		require.NoError(t, err)
	}
	// Three concurrent failures alone must not degrade a high-volume account.
	require.Equal(t, service.AccountHealthStateWarming, snapshot.State)
	require.Equal(t, 100.0, snapshot.Score)
	require.Equal(t, policy.ConsecutiveFailures, snapshot.ConsecutiveFailures)
	require.EqualValues(t, policy.ConsecutiveFailures, snapshot.WindowFailureCount)
	require.Equal(t, "upstream_http_502", snapshot.LastFailureReason)
	require.Equal(t, now.Unix(), snapshot.LastFailureAtUnix)
	require.Zero(t, snapshot.OpenUntilUnix)

	// Require 30 samples plus at least 10 attributable errors (>=25%).
	for attempt := 4; attempt <= 10; attempt++ {
		var err error
		snapshot, err = store.Record(ctx, service.AccountHealthEvent{AccountID: 77, FailureReason: "transport_timeout"}, policy)
		require.NoError(t, err)
	}
	for attempt := 11; attempt <= 30; attempt++ {
		var err error
		snapshot, err = store.Record(ctx, service.AccountHealthEvent{AccountID: 77, Success: true, LatencyMs: 250}, policy)
		require.NoError(t, err)
	}
	require.Equal(t, service.AccountHealthStateOpen, snapshot.State)
	require.InDelta(t, 66.6667, snapshot.Score, 0.01)
	require.EqualValues(t, 30, snapshot.WindowSampleCount)
	require.EqualValues(t, 10, snapshot.WindowFailureCount)
	require.InDelta(t, 1.0/3, snapshot.WindowErrorRate, 0.0001)
	require.Equal(t, "transport_timeout", snapshot.LastFailureReason)
	require.Equal(t, now.Unix(), snapshot.LastSuccessAtUnix)
	require.Zero(t, snapshot.OpenCount)
	require.Zero(t, snapshot.OpenUntilUnix, "advisory health state does not create a cooldown")

	// With enough successful requests the same account becomes healthy again.
	for attempt := 0; attempt < 22; attempt++ {
		var err error
		snapshot, err = store.Record(ctx, service.AccountHealthEvent{AccountID: 77, Success: true}, policy)
		require.NoError(t, err)
	}
	require.Equal(t, service.AccountHealthStateHealthy, snapshot.State)
	require.Greater(t, snapshot.Score, policy.DegradedScore)
	require.Zero(t, snapshot.ConsecutiveFailures)

	server.SetTime(now.Add(61 * time.Second))
	snapshot, err := store.Record(ctx, service.AccountHealthEvent{AccountID: 77, Success: true}, policy)
	require.NoError(t, err)
	require.EqualValues(t, 1, snapshot.WindowSampleCount)
	require.Zero(t, snapshot.WindowFailureCount)
	require.Equal(t, service.AccountHealthStateWarming, snapshot.State)
	require.Zero(t, snapshot.OpenUntilUnix)
}

func TestAccountHealthCacheLimitsHalfOpenProbesAcrossCallers(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	store, ok := NewTempUnschedCache(client).(service.AccountHealthCache)
	require.True(t, ok)
	ctx := context.Background()

	firstToken, acquired, err := store.AcquireProbe(ctx, 88, 1, 30*time.Second)
	require.NoError(t, err)
	require.True(t, acquired)
	require.NotEmpty(t, firstToken)

	_, acquired, err = store.AcquireProbe(ctx, 88, 1, 30*time.Second)
	require.NoError(t, err)
	require.False(t, acquired)

	require.NoError(t, store.ReleaseProbe(ctx, 88, firstToken))
	_, acquired, err = store.AcquireProbe(ctx, 88, 1, 30*time.Second)
	require.NoError(t, err)
	require.True(t, acquired)
}

func TestAccountHealthCacheGetBatchSkipsMissingAccounts(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	store, ok := NewTempUnschedCache(client).(service.AccountHealthCache)
	require.True(t, ok)
	ctx := context.Background()

	_, err := store.Record(ctx, service.AccountHealthEvent{AccountID: 91, Success: true}, testAccountHealthPolicy())
	require.NoError(t, err)
	snapshots, err := store.GetBatch(ctx, []int64{90, 91})
	require.NoError(t, err)
	require.NotContains(t, snapshots, int64(90))
	require.Contains(t, snapshots, int64(91))
}
