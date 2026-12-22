package service

import (
	"context"
	"errors"
	"sync/atomic"
	"time"
)

// A window contains *operations*, not requests: one slow 256-reader batch
// must not count as 256 independent signals. Keep the phases separate
// so fast Redis commands cannot hide a saturated PostgreSQL writer.
type dispatchPhase uint8

const (
	dispatchRedis dispatchPhase = iota
	dispatchRead
	dispatchWrite
	dispatchPublish
	dispatchSettle
	dispatchPhaseCount
)

type dispatchSample struct{ count, slow int }
type dispatchControl struct {
	window, max, floor int
	target             time.Duration // zero disables feedback
	since              time.Time
	samples            [dispatchPhaseCount]dispatchSample
	bad, good          int
}

func newDispatchControl(limit, targetMS int) dispatchControl {
	if targetMS == 0 {
		targetMS = 100
	}
	return dispatchControl{window: limit, max: limit, floor: max(1, limit/4), target: time.Duration(targetMS) * time.Millisecond}
}

// No polling or per-user timers. Two consecutive busy seconds reduce the
// window multiplicatively. Recovery probes grow additively, below a hard
// ceiling. Lack of observations and caller cancellations aren't successes.
func (c *dispatchControl) record(now time.Time, phase dispatchPhase, slow bool) {
	elapsed := now.Sub(c.since)
	if c.since.IsZero() || elapsed >= 3*time.Second {
		c.since = now
		c.bad, c.good = 0, 0
		clear(c.samples[:])
	} else if elapsed >= time.Second {
		busy, healthy := false, true
		var total int
		for _, s := range c.samples {
			total += s.count
			if s.slow >= 2 && 4*s.slow >= s.count {
				busy = true
			}
			if s.slow > 0 {
				healthy = false
			}
		}
		switch {
		case busy:
			c.good = 0
			c.bad++
			if c.bad >= 2 {
				c.window = max(c.floor, 3*c.window/4)
				c.bad = 0
			}
		case healthy && total >= 4:
			c.bad = 0
			c.good++
			if c.good >= 2 {
				c.window = min(c.max, c.window+max(1, c.max/8))
				c.good = 0
			}
		default:
			c.bad, c.good = 0, 0
		}
		c.since = now
		clear(c.samples[:])
	}
	c.samples[phase].count++
	if slow {
		c.samples[phase].slow++
	}
}

// Process-local metrics only. Never read these counters to make a decision.
var dispatchMetrics struct {
	window, ceiling, capacity atomic.Int64
	cuts, increases           atomic.Uint64
}

func (g *adaptiveDispatchGate) publishLimits() {
	dispatchMetrics.window.Store(int64(g.control.window))
	dispatchMetrics.ceiling.Store(int64(g.control.max))
	dispatchMetrics.capacity.Store(int64(g.instanceOutstanding))
}

func (g *adaptiveDispatchGate) observe(phase dispatchPhase, started time.Time, err error) {
	if g == nil || g.control.target == 0 || errors.Is(err, context.Canceled) || errors.Is(err, ErrBillingAdmissionBusy) || errors.Is(err, ErrInsufficientBalance) {
		return
	}
	slow := err != nil || time.Since(started) >= g.control.target
	g.mu.Lock()
	defer g.mu.Unlock()
	before := g.control.window
	g.control.record(time.Now(), phase, slow)
	if before == g.control.window {
		return
	}
	g.publishLimits()
	if g.control.window < before {
		dispatchMetrics.cuts.Add(1)
		return
	}
	dispatchMetrics.increases.Add(1)
	g.pumpLocked()
}

func (s *BillingCacheService) observeDispatchSQL(phase dispatchPhase, started time.Time, err error) {
	if s == nil {
		return
	}
	if b := s.adaptiveBalanceBatch; b != nil {
		b.dispatch.observe(phase, started, err)
	}
}
