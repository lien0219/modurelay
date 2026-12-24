package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type retryProofFake struct {
	balanceRecoveryStore
	err   error
	last  string
	key   string
	calls int
}

func (f *retryProofFake) ReleaseProvenHolds(_ context.Context, _ int64, ids []string, _ string, keys ...HoldProofKeys) error {
	if len(keys) > 0 {
		f.key = keys[0].Attempts[0].RequestID
	}
	f.calls++
	f.last = ids[0]
	return f.err
}

func TestHoldRecoveryProofBuffer(t *testing.T) {
	store := &retryProofFake{err: ErrHoldProofWriteInterrupted}
	runtime := &holdRecoveryRuntime{balanceRecoveryStore: store, queue: make(chan retryHoldProof, 1)}
	ctx := t.Context()
	ids := []string{"original"}
	keys := HoldProofKeys{Attempts: []HoldProofAttempt{{AccountID: 55, RequestID: "try-1"}}}
	require.ErrorIs(t, runtime.ReleaseProvenHolds(ctx, 42, ids, "all_rejected", keys), ErrHoldProofWriteInterrupted)
	keys.Attempts[0].RequestID = "changed"
	ids[0] = "changed"
	store.err = nil
	runtime.retryPending(ctx)
	require.Equal(t, "try-1", store.key)
	require.Equal(t, "original", store.last)
	require.Empty(t, runtime.queue)
	store.err = errors.New("conflicting decision")
	require.Error(t, runtime.ReleaseProvenHolds(ctx, 42, ids, "never_sent"))
	require.Empty(t, runtime.queue)
	store.err = ErrHoldProofWriteInterrupted
	require.Error(t, runtime.ReleaseProvenHolds(ctx, 42, ids, "never_sent"))
	calls := store.calls
	for range 10 {
		runtime.retryPending(ctx)
	}
	require.Equal(t, calls+6, store.calls)
	require.Empty(t, runtime.queue)
}

type pressureReader struct{ ids []int64 }

func (r *pressureReader) DepletedHoldWallets(_ context.Context, ids []int64) ([]int64, error) {
	r.ids = ids
	return ids[:1], nil
}
func TestHoldPressureOnlyConsecutiveDenials(t *testing.T) {
	reader := &pressureReader{}
	p := &holdPressure{store: reader, pending: make(chan int64, 128)}
	now := time.Now()
	p.observe(42, true, now)
	p.observe(42, true, now)
	p.observe(42, false, now)
	p.observe(43, true, now)
	p.observe(43, true, now)
	p.observe(43, true, now.Add(time.Minute))
	p.observe(42, true, now)
	p.observe(42, true, now)
	require.Empty(t, p.pending)
	for range 100 {
		p.observe(42, true, now)
	}
	require.Len(t, p.pending, 1)
	require.Empty(t, reader.ids, "no I/O on admission")
	before := holdDepletedStreaks.Load()
	p.check(t.Context())
	require.Equal(t, []int64{42}, reader.ids)
	require.Equal(t, before+1, holdDepletedStreaks.Load())
	for i := int64(100); i < 5000; i++ {
		for range 3 {
			p.observe(i, true, now)
		}
	}
	require.Len(t, p.pending, 128)
	for i := range p.shards {
		require.LessOrEqual(t, len(p.shards[i].users), 64)
	}
}

type mergeFailure struct{}

func (mergeFailure) MergeHoldPressure(context.Context, []HoldPressureSample) ([]int64, error) {
	return nil, errors.New("offline")
}
func TestHoldPressureRedisUnavailableFallsBack(t *testing.T) {
	reader := &pressureReader{}
	p := &holdPressure{store: reader, shared: mergeFailure{}, pending: make(chan int64, 128)}
	for range 3 {
		p.observe(42, true, time.Now())
	}
	require.Empty(t, reader.ids)
	p.check(t.Context())
	require.Equal(t, []int64{42}, reader.ids)
}

type pressureMergeStub struct {
	received []HoldPressureSample
	hits     []int64
}

func (m *pressureMergeStub) MergeHoldPressure(_ context.Context, samples []HoldPressureSample) ([]int64, error) {
	m.received = append(m.received, samples...)
	return m.hits, nil
}
func TestHoldPressureCoalescesAndConfirmsSharedClaim(t *testing.T) {
	reader := &pressureReader{}
	merger := &pressureMergeStub{hits: []int64{42}}
	p := &holdPressure{store: reader, shared: merger, pending: make(chan int64, 128)}
	start := time.Now()
	for i := range 100 {
		p.observe(42, false, start.Add(time.Duration(i)*time.Microsecond))
	}
	p.observe(42, true, start.Add(time.Second))
	require.Empty(t, reader.ids)
	require.Empty(t, merger.received)
	p.check(t.Context())
	require.Equal(t, []int64{42}, reader.ids)
	require.Len(t, merger.received, 1)
	require.Equal(t, start.Add(99*time.Microsecond).UnixMicro(), merger.received[0].Reset)
	require.Equal(t, start.Add(time.Second).UnixMicro(), merger.received[0].Denials[2])
	merger.hits = nil
	reader.ids = nil
	for range 3 {
		p.observe(43, true, start)
	}
	p.check(t.Context())
	require.Empty(t, reader.ids, "a peer already owns the shared claim")
}
