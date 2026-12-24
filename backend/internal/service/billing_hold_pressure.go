package service

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"
)

// Track hold-only refusals off the financial path. Coalesce outcomes locally
// and merge bounded samples in shared Redis. No per-user timers or labels.
// Local streaks remain a fallback when Redis is unavailable.
type holdPressureStore interface {
	DepletedHoldWallets(context.Context, []int64) ([]int64, error)
}

// HoldPressureSample retains the latest successful/non-hold decision and
// the three most recent denials after it. No request or API key is exported.
type HoldPressureSample struct {
	UserID  int64
	Reset   int64
	Denials [3]int64
}

type holdPressureMerger interface {
	MergeHoldPressure(context.Context, []HoldPressureSample) ([]int64, error)
}

type holdDenialWindow struct {
	start time.Time
	count int
}
type holdDenialShard struct {
	mu      sync.Mutex
	users   map[int64]holdDenialWindow
	samples map[int64]HoldPressureSample
	active  atomic.Bool
}
type holdPressure struct {
	shards  [64]holdDenialShard
	pending chan int64
	store   holdPressureStore
	shared  holdPressureMerger
}

var holdDenialStreaks, holdDepletedStreaks, holdPressureDropped atomic.Uint64

func (p *holdPressure) observe(uid int64, denied bool, now time.Time) {
	if p == nil || uid <= 0 {
		return
	}
	shard := &p.shards[uid%int64(len(p.shards))]
	if p.shared == nil && !denied && !shard.active.Load() {
		return
	}
	shard.mu.Lock()
	defer shard.mu.Unlock()
	if p.shared != nil {
		if shard.samples == nil {
			shard.samples = make(map[int64]HoldPressureSample)
		}
		sample, ok := shard.samples[uid]
		if !ok && len(shard.samples) >= 64 {
			holdPressureDropped.Add(1)
		} else {
			sample.UserID = uid
			if !denied {
				sample.Reset = now.UnixMicro()
				sample.Denials = [3]int64{}
			} else {
				sample.Denials = [3]int64{sample.Denials[1], sample.Denials[2], now.UnixMicro()}
			}
			shard.samples[uid] = sample
		}
	}
	if !denied {
		delete(shard.users, uid)
		if len(shard.users) == 0 {
			shard.active.Store(false)
		}
		return
	}
	if shard.users == nil {
		shard.users = make(map[int64]holdDenialWindow)
	}
	window, found := shard.users[uid]
	if !found && len(shard.users) >= 64 {
		for id, w := range shard.users {
			if now.Sub(w.start) >= time.Minute {
				delete(shard.users, id)
			}
		}
		if len(shard.users) >= 64 {
			holdPressureDropped.Add(1)
			return
		}
	}
	if !found || now.Sub(window.start) >= time.Minute {
		window = holdDenialWindow{start: now}
	}
	if window.count >= 3 {
		return
	}
	window.count++
	shard.users[uid] = window
	shard.active.Store(true)
	if window.count == 3 {
		select {
		case p.pending <- uid:
		default:
			holdPressureDropped.Add(1)
		}
	}
}

func (p *holdPressure) flushShared(ctx context.Context) ([]int64, error) {
	var samples []HoldPressureSample
	for i := range p.shards {
		shard := &p.shards[i]
		shard.mu.Lock()
		for _, sample := range shard.samples {
			samples = append(samples, sample)
		}
		clear(shard.samples)
		shard.mu.Unlock()
	}
	if len(samples) == 0 {
		return nil, nil
	}
	run, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	return p.shared.MergeHoldPressure(run, samples)
}

func (p *holdPressure) check(ctx context.Context) {
	// Only this worker consumes the local channel. A successful merge is
	// authoritative for alerting; never emit both local and shared claims.
	ids := make([]int64, len(p.pending))
	for i := range ids {
		ids[i] = <-p.pending
	}
	if p.shared != nil {
		merged, err := p.flushShared(ctx)
		if err == nil {
			ids = merged
		} else if ctx.Err() == nil {
			holdPressureDropped.Add(1)
			slog.Warn("billing.hold_pressure_merge_failed", "error", err)
			ids = append(ids, merged...)
		}
	}
	if len(ids) == 0 {
		return
	}
	unique := make(map[int64]struct{}, len(ids))
	distinct := ids[:0]
	for _, id := range ids {
		if _, ok := unique[id]; !ok {
			unique[id] = struct{}{}
			distinct = append(distinct, id)
		}
	}
	holdDenialStreaks.Add(uint64(len(distinct)))
	if len(distinct) > 128 {
		holdPressureDropped.Add(uint64(len(distinct) - 128))
		distinct = distinct[:128]
	}
	ids = distinct
	run, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	users, err := p.store.DepletedHoldWallets(run, ids)
	if err != nil {
		if ctx.Err() == nil {
			holdPressureDropped.Add(uint64(len(ids)))
			slog.Warn("billing.hold_pressure_check_failed", "error", err)
		}
		return
	}
	if len(users) > 0 {
		holdDepletedStreaks.Add(uint64(len(users)))
		slog.Warn("billing.hold_denial_streak_depleted", "user_ids", users, "users", len(users))
	}
}
