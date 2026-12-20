package service

import (
	"context"
	"sync"
	"sync/atomic"
	"time"
)

const (
	durableBalanceAdmissionMax          = 32
	durableBalanceAdmissionWait         = 100 * time.Millisecond
	durableBalanceAdmissionWaitersRatio = 4 // bounded independently of gateway in-flight limits
)

func durableBalanceAdmissionLimit(maxOpen int) int {
	// Keep most of the primary pool available for other request work. This
	// is a per-process SQL concurrency bound, not an in-flight request cap.
	return min(durableBalanceAdmissionMax, max(1, maxOpen/4))
}

type durableBalanceAdmissionGate struct {
	slots   chan struct{}
	waiting atomic.Int64
	shards  [durableBalanceAdmissionMax]durableBalanceAdmissionShard
}

func newDurableBalanceAdmissionGate(maxOpen int) *durableBalanceAdmissionGate {
	return &durableBalanceAdmissionGate{slots: make(chan struct{}, durableBalanceAdmissionLimit(maxOpen))}
}

type durableBalanceAdmissionShard struct {
	mu    sync.Mutex
	users map[int64]struct{} // includes waiting as well as executing users
}

// A successful permit is used exactly once, by the caller's defer. A value
// avoids retaining an allocated closure for every balance read or hold write.
type durableBalanceAdmissionPermit struct {
	gate   *durableBalanceAdmissionGate
	shard  *durableBalanceAdmissionShard
	userID int64
}

func (p durableBalanceAdmissionPermit) unclaimUser() {
	if p.shard == nil {
		return // read-only group owns a SQL slot, not one wallet claim
	}
	p.shard.mu.Lock()
	delete(p.shard.users, p.userID)
	p.shard.mu.Unlock()
}

func (p durableBalanceAdmissionPermit) release() {
	p.unclaimUser()
	<-p.gate.slots
}

// Guard both early primary balance reads and hold commits. A duplicate user
// still fails immediately. Only a small number of distinct users may wait in
// memory, without holding a connection or waking the entire queue on release.
func (s *BillingCacheService) acquireDurableBalanceAdmission(ctx context.Context, userID int64) (durableBalanceAdmissionPermit, error) {
	g := s.durableBalanceAdmission
	if g == nil {
		return durableBalanceAdmissionPermit{}, ErrBillingServiceUnavailable
	}
	if err := ctx.Err(); err != nil {
		return durableBalanceAdmissionPermit{}, ErrBillingServiceUnavailable.WithCause(err)
	}
	shard := &g.shards[uint64(userID)%uint64(len(g.shards))]
	shard.mu.Lock()
	if _, exists := shard.users[userID]; exists {
		shard.mu.Unlock()
		billingInflightCounters.busyLocalUser.Add(1)
		return durableBalanceAdmissionPermit{}, ErrBillingAdmissionBusy
	}
	ready, accepted := g.tryAdmit()
	if !accepted {
		shard.mu.Unlock()
		return durableBalanceAdmissionPermit{}, ErrBillingAdmissionBusy
	}
	if shard.users == nil {
		shard.users = make(map[int64]struct{})
	}
	shard.users[userID] = struct{}{}
	shard.mu.Unlock()
	permit := durableBalanceAdmissionPermit{gate: g, shard: shard, userID: userID}
	if ready {
		return permit, nil
	}
	return permit.wait(ctx)
}

func (g *durableBalanceAdmissionGate) tryAdmit() (ready, accepted bool) {
	select {
	case g.slots <- struct{}{}:
		return true, true
	default:
		if takeGatewayAdmissionSlot(&g.waiting, cap(g.slots)*durableBalanceAdmissionWaitersRatio) {
			return false, true
		}
		billingInflightCounters.busyLocalCapacity.Add(1)
		return false, false
	}
}

// A group is a single read-only statement. The adaptive scheduler already
// owns its turns; this checks the SAME SQL budget as individual operations,
// without making one wallet's separate writer gate reject unaffected peers.
func (g *durableBalanceAdmissionGate) acquireReadGroup(ctx context.Context) (durableBalanceAdmissionPermit, error) {
	if err := ctx.Err(); err != nil {
		return durableBalanceAdmissionPermit{}, ErrBillingServiceUnavailable.WithCause(err)
	}
	ready, accepted := g.tryAdmit()
	if !accepted {
		return durableBalanceAdmissionPermit{}, ErrBillingAdmissionBusy
	}
	p := durableBalanceAdmissionPermit{gate: g}
	if ready {
		return p, nil
	}
	return p.wait(ctx)
}

func (p durableBalanceAdmissionPermit) wait(ctx context.Context) (durableBalanceAdmissionPermit, error) {
	defer p.gate.waiting.Add(-1)
	billingInflightCounters.localWaits.Add(1)
	started := time.Now()
	defer func() { ObserveDurableBalanceAdmission(durableBalanceLocalSQLWait, time.Since(started)) }()
	deadline := started.Add(durableBalanceAdmissionWait)
	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()
	select {
	case p.gate.slots <- struct{}{}:
		// A release can race either timeout or caller cancellation.
		if ctx.Err() == nil && time.Now().Before(deadline) {
			billingInflightCounters.localWaitAdmitted.Add(1)
			return p, nil
		}
		p.release()
	case <-ctx.Done():
		p.unclaimUser()
	case <-timer.C:
		p.unclaimUser()
	}
	if err := ctx.Err(); err != nil {
		return durableBalanceAdmissionPermit{}, ErrBillingServiceUnavailable.WithCause(err)
	}
	billingInflightCounters.busyLocalCapacity.Add(1)
	return durableBalanceAdmissionPermit{}, ErrBillingAdmissionBusy
}
