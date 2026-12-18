package service

import (
	"context"
	"sync"
	"sync/atomic"
	"time"
)

const (
	apiKeyLastUsedQueueLimit     = 4096
	apiKeyLastUsedBatchLimit     = 128
	apiKeyLastUsedDebounceSlots  = 32768
	apiKeyLastUsedFlushInterval  = 200 * time.Millisecond
	apiKeyLastUsedWriteTimeout   = time.Second
	apiKeyLastUsedShutdownBudget = 3 * time.Second
)

// apiKeyLastUsedBatchStore is optional for alternate repositories. Nothing in
// the queue controls authentication, quota, reservation or settlement.
type apiKeyLastUsedBatchStore interface {
	BatchUpdateLastUsed(context.Context, map[int64]time.Time) error
}

type apiKeyLastUsedMark struct {
	keyID     int64
	observed  time.Time
	nextTouch time.Time
}

type apiKeyLastUsedBatcher struct {
	store   apiKeyLastUsedBatchStore
	mu      sync.Mutex
	pending map[int64]time.Time
	// FIFO of distinct queued keys; a hot key replaces its timestamp in place.
	order [apiKeyLastUsedQueueLimit]int64
	head  int
	// A small fixed-size debounce cache. Collisions may permit an early touch,
	// but cannot drop another key's pending work or grow instance memory.
	marks                [apiKeyLastUsedDebounceSlots]apiKeyLastUsedMark
	closed               bool
	wake, stopping, done chan struct{}
}

var apiKeyLastUsedCounters struct {
	pending                           atomic.Int64
	batches, flushed, errors, dropped atomic.Uint64
}

// APIKeyLastUsedBatchMetrics are local, fixed-cardinality activity counters.
type APIKeyLastUsedBatchMetrics struct {
	Pending                           int64
	Batches, Flushed, Errors, Dropped uint64
}

func APIKeyLastUsedMetricsSnapshot() APIKeyLastUsedBatchMetrics {
	return APIKeyLastUsedBatchMetrics{
		Pending: apiKeyLastUsedCounters.pending.Load(),
		Batches: apiKeyLastUsedCounters.batches.Load(),
		Flushed: apiKeyLastUsedCounters.flushed.Load(),
		Errors:  apiKeyLastUsedCounters.errors.Load(),
		Dropped: apiKeyLastUsedCounters.dropped.Load(),
	}
}

func newAPIKeyLastUsedBatcher(store apiKeyLastUsedBatchStore) *apiKeyLastUsedBatcher {
	return &apiKeyLastUsedBatcher{
		store: store, pending: make(map[int64]time.Time), wake: make(chan struct{}, 1),
		stopping: make(chan struct{}), done: make(chan struct{}),
	}
}

// startLastUsedBatch is called by the provider before publishing the service.
func (s *APIKeyService) startLastUsedBatch() {
	if store, ok := s.apiKeyRepo.(apiKeyLastUsedBatchStore); ok {
		s.lastUsedBatch = newAPIKeyLastUsedBatcher(store)
		go s.lastUsedBatch.run()
	}
}

// StopLastUsedBatch closes admission and gives the best-effort worker a bounded
// drain window, before the service's database is closed.
func (s *APIKeyService) StopLastUsedBatch() {
	if s == nil || s.lastUsedBatch == nil {
		return
	}
	b := s.lastUsedBatch
	b.mu.Lock()
	if !b.closed {
		b.closed = true
		close(b.stopping)
	}
	b.mu.Unlock()
	<-b.done
}

func (b *apiKeyLastUsedBatcher) mark(keyID int64) *apiKeyLastUsedMark {
	return &b.marks[uint64(keyID)%uint64(len(b.marks))]
}

func (b *apiKeyLastUsedBatcher) record(keyID int64, at time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return
	}
	mark := b.mark(keyID)
	if queuedAt, exists := b.pending[keyID]; exists {
		if at.After(queuedAt) {
			b.pending[keyID] = at
			*mark = apiKeyLastUsedMark{keyID: keyID, observed: at, nextTouch: at.Add(apiKeyLastUsedMinTouch)}
		}
		return
	}
	if mark.keyID == keyID && at.Before(mark.nextTouch) {
		return
	}
	if len(b.pending) == apiKeyLastUsedQueueLimit {
		apiKeyLastUsedCounters.dropped.Add(1)
		return
	}
	b.order[(b.head+len(b.pending))%len(b.order)] = keyID
	b.pending[keyID] = at
	*mark = apiKeyLastUsedMark{keyID: keyID, observed: at, nextTouch: at.Add(apiKeyLastUsedMinTouch)}
	apiKeyLastUsedCounters.pending.Add(1)
	if len(b.pending) >= apiKeyLastUsedBatchLimit {
		b.signal()
	}
}

func (b *apiKeyLastUsedBatcher) signal() {
	select {
	case b.wake <- struct{}{}:
	default:
	}
}

func (b *apiKeyLastUsedBatcher) take() map[int64]time.Time {
	b.mu.Lock()
	defer b.mu.Unlock()
	n := min(apiKeyLastUsedBatchLimit, len(b.pending))
	if n == 0 {
		return nil
	}
	batch := make(map[int64]time.Time, n)
	for range n {
		keyID := b.order[b.head]
		b.head = (b.head + 1) % len(b.order)
		batch[keyID] = b.pending[keyID]
		delete(b.pending, keyID)
	}
	apiKeyLastUsedCounters.pending.Add(-int64(n))
	return batch
}

func (b *apiKeyLastUsedBatcher) flush(parent context.Context) (int, error) {
	batch := b.take()
	if len(batch) == 0 {
		return 0, nil
	}
	ctx, cancel := context.WithTimeout(parent, apiKeyLastUsedWriteTimeout)
	err := b.store.BatchUpdateLastUsed(ctx, batch)
	cancel()
	if err == nil {
		apiKeyLastUsedCounters.batches.Add(1)
		apiKeyLastUsedCounters.flushed.Add(uint64(len(batch)))
		return len(batch), nil
	}
	// Preserve best-effort semantics. Do not spin on or unboundedly retain
	// failed rows. A future request can record fresh activity after backoff.
	next := time.Now().Add(apiKeyLastUsedFailBackoff)
	b.mu.Lock()
	for keyID, observed := range batch {
		if mark := b.mark(keyID); mark.keyID == keyID && mark.observed.Equal(observed) {
			mark.nextTouch = next
		}
	}
	b.mu.Unlock()
	apiKeyLastUsedCounters.errors.Add(1)
	apiKeyLastUsedCounters.dropped.Add(uint64(len(batch)))
	return len(batch), err
}

func (b *apiKeyLastUsedBatcher) run() {
	defer close(b.done)
	ticker := time.NewTicker(apiKeyLastUsedFlushInterval)
	defer ticker.Stop()
	var retryAt time.Time
	for {
		// Give shutdown priority over a continuously full queue.
		select {
		case <-b.stopping:
			b.drain()
			return
		default:
		}
		select {
		case <-b.stopping:
			b.drain()
			return
		case <-ticker.C:
		case <-b.wake:
		}
		if time.Now().Before(retryAt) {
			continue
		}
		if _, err := b.flush(context.Background()); err != nil {
			retryAt = time.Now().Add(apiKeyLastUsedFailBackoff)
			continue
		}
		b.mu.Lock()
		ready := len(b.pending) >= apiKeyLastUsedBatchLimit
		b.mu.Unlock()
		if ready {
			b.signal()
		}
	}
}

func (b *apiKeyLastUsedBatcher) drain() {
	ctx, cancel := context.WithTimeout(context.Background(), apiKeyLastUsedShutdownBudget)
	defer cancel()
	for ctx.Err() == nil {
		if n, err := b.flush(ctx); n == 0 || err != nil {
			break
		}
	}
	b.mu.Lock()
	left := len(b.pending)
	clear(b.pending)
	b.mu.Unlock()
	apiKeyLastUsedCounters.pending.Add(-int64(left))
	apiKeyLastUsedCounters.dropped.Add(uint64(left))
}
