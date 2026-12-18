//go:build unit

package service

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type batchLastUsedRepoProbe struct {
	APIKeyRepository
	directCalls atomic.Int64
	started     chan map[int64]time.Time
	release     chan struct{}
}

func (r *batchLastUsedRepoProbe) UpdateLastUsed(context.Context, int64, time.Time) error {
	r.directCalls.Add(1)
	return errors.New("activity write ran in the authenticated request")
}

func (r *batchLastUsedRepoProbe) BatchUpdateLastUsed(ctx context.Context, entries map[int64]time.Time) error {
	select {
	case r.started <- entries:
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case <-r.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestProvidedAPIKeyServiceDoesNotWaitForLastUsedStorage(t *testing.T) {
	repo := &batchLastUsedRepoProbe{started: make(chan map[int64]time.Time, 4), release: make(chan struct{})}
	svc := ProvideAPIKeyService(repo, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	t.Cleanup(func() {
		close(repo.release)
		svc.StopLastUsedBatch()
	})

	ctx, cancel := context.WithCancel(context.Background())
	err := svc.TouchLastUsed(ctx, 73)
	cancel() // DB activity has an independent bounded worker context.
	require.NoError(t, err)
	select {
	case updates := <-repo.started:
		require.Len(t, updates, 1)
		require.False(t, updates[73].IsZero())
	case <-time.After(2 * time.Second):
		t.Fatal("accepted activity never reached the batch writer")
	}

	// Another authenticated request must also return while the first batch
	// is still deliberately blocked at the database boundary.
	done := make(chan error, 1)
	go func() { done <- svc.TouchLastUsed(context.Background(), 74) }()
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(500 * time.Millisecond):
		t.Fatal("request waited for the blocked activity writer")
	}
	require.Zero(t, repo.directCalls.Load())
}

func TestAPIKeyLastUsedBatchCoalescesAndBoundsDistinctKeys(t *testing.T) {
	b := newAPIKeyLastUsedBatcher(nil)
	defer func() {
		for b.take() != nil {
		}
	}()
	at := time.Now()
	b.record(1, at)
	latest := at.Add(time.Second)
	b.record(1, latest)
	b.record(1, at) // delayed older observations cannot replace the queued timestamp
	for id := int64(2); id <= apiKeyLastUsedQueueLimit; id++ {
		b.record(id, at)
	}
	start := APIKeyLastUsedMetricsSnapshot()
	b.record(apiKeyLastUsedQueueLimit+1, at)
	require.Len(t, b.pending, apiKeyLastUsedQueueLimit)
	require.Equal(t, start.Dropped+1, APIKeyLastUsedMetricsSnapshot().Dropped)
	batch := b.take()
	require.Len(t, batch, apiKeyLastUsedBatchLimit)
	require.Equal(t, latest, batch[1])
	require.Equal(t, at, batch[apiKeyLastUsedBatchLimit])
	require.NotContains(t, batch, int64(apiKeyLastUsedBatchLimit+1))
	b.record(1, latest.Add(time.Millisecond))
	require.NotContains(t, b.pending, int64(1), "in-flight observations remain debounced")
	b.record(apiKeyLastUsedQueueLimit+1, at.Add(time.Millisecond))
	require.Contains(t, b.pending, int64(apiKeyLastUsedQueueLimit+1), "queue overflow does not suppress a later accepted observation")
}

type lastUsedBatchStoreFunc func(context.Context, map[int64]time.Time) error

func (f lastUsedBatchStoreFunc) BatchUpdateLastUsed(ctx context.Context, updates map[int64]time.Time) error {
	return f(ctx, updates)
}

func TestAPIKeyLastUsedBatchFailureUsesBoundedBackoff(t *testing.T) {
	b := newAPIKeyLastUsedBatcher(lastUsedBatchStoreFunc(func(context.Context, map[int64]time.Time) error { return errors.New("db unavailable") }))
	at := time.Now()
	b.record(8, at)
	start := APIKeyLastUsedMetricsSnapshot()
	n, err := b.flush(context.Background())
	require.Equal(t, 1, n)
	require.Error(t, err)
	m := APIKeyLastUsedMetricsSnapshot()
	require.Equal(t, start.Errors+1, m.Errors)
	require.Equal(t, start.Dropped+1, m.Dropped)
	b.record(8, at.Add(time.Millisecond))
	require.Empty(t, b.pending)
	b.record(8, b.mark(8).nextTouch.Add(time.Millisecond))
	require.Len(t, b.pending, 1)
	_ = b.take()
}

func TestAPIKeyLastUsedBatchShutdownDrainsAndClosesAdmission(t *testing.T) {
	written := make(chan map[int64]time.Time, 1)
	b := newAPIKeyLastUsedBatcher(lastUsedBatchStoreFunc(func(_ context.Context, updates map[int64]time.Time) error { written <- updates; return nil }))
	svc := &APIKeyService{lastUsedBatch: b}
	b.record(4, time.Now())
	go b.run()
	svc.StopLastUsedBatch()
	svc.StopLastUsedBatch()
	require.NotEmpty(t, <-written)
	require.NoError(t, svc.TouchLastUsed(context.Background(), 5))
	require.Empty(t, b.pending)
}
