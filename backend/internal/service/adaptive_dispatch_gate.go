package service

import (
	"container/list"
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
)

const adaptiveDispatchFrontWait = 200 * time.Millisecond

var (
	errAdaptiveDispatchQueueFull    = fmt.Errorf("%w: billing handoff buffer full", ErrUserSlotBatchBusy)
	errAdaptiveDispatchQueueTimeout = fmt.Errorf("%w: billing handoff wait expired", ErrUserSlotBatchBusy)
)

// The handoff lasts from before the Redis acquire through the first hold.
// Waiting capacity is separate from the live SQL/Redis execution window.
// A waiter owns no connection or upstream slot. All scheduling state, including
// cancellation vs grant, is serialized under mu. Never do I/O under this lock.
type adaptiveDispatchGate struct {
	waits                                  config.AdaptiveAdmissionWaits
	admission                              config.GatewayAdmissionConfig
	instanceOutstanding, walletOutstanding int
	walletActive                           int64
	mu                                     sync.Mutex
	wallets                                map[int64]*adaptiveDispatchWallet
	outstanding, active                    int
	lanes                                  [2]dispatchLane // ordinary and shared burst
	next                                   int
	control                                dispatchControl
}

type dispatchLane struct {
	ready                        list.List // one entry per waiting wallet, not one per request
	active, population, capacity int
}

type adaptiveDispatchWallet struct {
	lane   *dispatchLane
	ready  *list.Element
	queue  list.List
	active int
}

type adaptiveDispatchCredit struct {
	gate   *adaptiveDispatchGate
	wallet *adaptiveDispatchWallet
	userID int64
}

func newAdaptiveDispatchGate(redisDepth, billingDepth int) *adaptiveDispatchGate {
	depth := min(redisDepth, billingDepth)
	g := &adaptiveDispatchGate{
		instanceOutstanding: redisDepth, walletOutstanding: min(512, redisDepth/2),
		walletActive: int64(3 * adaptiveAdmissionPendingPerUser(depth) / 4),
		wallets:      make(map[int64]*adaptiveDispatchWallet),
	}
	g.lanes[0].capacity = redisDepth
	g.control.window = depth / 2
	g.control.max = g.control.window
	return g
}

func (g *adaptiveDispatchGate) configure(cfg *config.Config, redisDepth, billingDepth int) {
	g.waits = cfg.AdaptiveAdmissionWaits()
	if n := cfg.DispatchCapacity(); n > 0 {
		a := cfg.Gateway.Admission
		g.admission = a
		g.instanceOutstanding = n
		g.lanes[0].capacity, g.lanes[1].capacity, g.walletOutstanding = a.DispatchPartitions(n)
		depth := min(redisDepth, billingDepth)
		g.walletActive = int64(max(1, 3*elasticPendingPerUser(depth)/4))
		g.control = newDispatchControl(min(n, depth/2), a.DispatchTargetMS)
	}
	g.publishLimits()
}

func (g *adaptiveDispatchGate) walletLimit() int {
	return min(int(g.walletActive), max(1, g.control.window*3/4))
}

func (g *adaptiveDispatchGate) take(ctx, lifecycle context.Context, userID int64, entitlement int) (*adaptiveDispatchCredit, error) {
	if err := adaptiveDispatchContextError(ctx, lifecycle); err != nil {
		return nil, err
	}
	wait := startAdaptiveAdmissionWait(ctx, g.queueWaits().Dispatch)
	if !wait.until.After(wait.start) {
		return nil, adaptiveDispatchWaitError(ctx, lifecycle)
	}
	lane := &g.lanes[0]
	if g.admission.UsesBurstLane(entitlement) {
		lane = &g.lanes[1]
	}
	bound := min(g.walletOutstanding, max(UserSlotBatchMaxItems, entitlement))
	g.mu.Lock()
	w := g.wallets[userID]
	if g.outstanding >= g.instanceOutstanding || lane.population >= lane.capacity ||
		(w != nil && (w.lane != lane || w.active+w.queue.Len() >= bound)) {
		g.mu.Unlock()
		userSlotBatchCounters.dispatchQueueFull.Add(1)
		return nil, errAdaptiveDispatchQueueFull
	}
	if w == nil {
		w = &adaptiveDispatchWallet{lane: lane}
		g.wallets[userID] = w
	}
	g.outstanding++
	lane.population++
	// Fast path cannot pass an older runnable wallet. pumpLocked fills all
	// available grants before unlocking, unless every queued wallet is capped.
	if w.queue.Len() == 0 && g.active < g.control.window && w.active < g.walletLimit() && g.laneAvailable(lane) {
		g.grantLocked(w)
		g.mu.Unlock()
		return g.finish(ctx, lifecycle, userID, w, wait, false)
	}
	ready := make(chan struct{})
	entry := w.queue.PushBack(ready)
	if w.ready == nil {
		w.ready = lane.ready.PushBack(w)
	}
	userSlotBatchCounters.dispatchWaiting.Add(1)
	g.mu.Unlock()
	timer := time.NewTimer(time.Until(wait.until))
	defer timer.Stop()
	select {
	case <-ready:
	case <-timer.C:
	case <-ctx.Done():
	case <-lifecycle.Done():
	}
	userSlotBatchCounters.dispatchWaiting.Add(-1)
	ObserveDurableBalanceAdmission(durableBalanceDispatchQueue, time.Since(wait.start))
	// A deadline can race close(ready). The sender closes it under mu only
	// after transferring exactly one active grant.
	select {
	case <-ready:
	default:
		g.mu.Lock()
		select {
		case <-ready:
			g.mu.Unlock()
		default:
			w.queue.Remove(entry)
			w.unlinkIfEmpty()
			g.dropLocked(userID, w)
			g.mu.Unlock()
			return nil, adaptiveDispatchWaitError(ctx, lifecycle)
		}
	}
	return g.finish(ctx, lifecycle, userID, w, wait, true)
}

func (w *adaptiveDispatchWallet) unlinkIfEmpty() {
	if w.queue.Len() == 0 && w.ready != nil {
		w.lane.ready.Remove(w.ready)
		w.ready = nil
	}
}

func (g *adaptiveDispatchGate) grantLocked(w *adaptiveDispatchWallet) {
	g.active++
	w.active++
	w.lane.active++
}

func (g *adaptiveDispatchGate) dropLocked(userID int64, w *adaptiveDispatchWallet) {
	g.outstanding--
	w.lane.population--
	if w.active == 0 && w.queue.Len() == 0 {
		delete(g.wallets, userID)
	}
}

func (g *adaptiveDispatchGate) laneAvailable(l *dispatchLane) bool {
	// Multiple hot users combined cannot take the last quarter of the window.
	return l != &g.lanes[1] || l.active < max(1, 3*g.control.window/4)
}

// Alternate classes, then rotate wallets within a class. A capped wallet
// cannot block its peers. No goroutine, ticker or polling per waiting wallet.
func (g *adaptiveDispatchGate) pumpLocked() {
	for g.active < g.control.window {
		granted := false
		for range len(g.lanes) {
			l := &g.lanes[g.next]
			g.next = 1 - g.next
			if !g.laneAvailable(l) {
				continue
			}
			for e := l.ready.Front(); e != nil; e = e.Next() {
				w, ok := e.Value.(*adaptiveDispatchWallet)
				if !ok {
					panic("invalid dispatch wallet")
				}
				if w.active >= g.walletLimit() {
					continue
				}
				notify, ok := w.queue.Remove(w.queue.Front()).(chan struct{})
				if !ok {
					panic("invalid dispatch waiter")
				}
				g.grantLocked(w)
				l.ready.MoveToBack(e)
				w.unlinkIfEmpty()
				close(notify)
				granted = true
				break
			}
			if granted {
				break
			}
		}
		if !granted {
			return
		}
	}
}

func (g *adaptiveDispatchGate) finish(ctx, lifecycle context.Context, userID int64, w *adaptiveDispatchWallet, wait adaptiveAdmissionWait, queued bool) (*adaptiveDispatchCredit, error) {
	credit := &adaptiveDispatchCredit{gate: g, wallet: w, userID: userID}
	userSlotBatchCounters.dispatchActive.Add(1)
	if err := adaptiveDispatchContextError(ctx, lifecycle); err != nil {
		credit.release()
		return nil, err
	}
	if queued {
		now := time.Now()
		if !now.Before(wait.until) {
			credit.release()
			return nil, adaptiveDispatchWaitError(ctx, lifecycle)
		}
		wait.waited = now.Sub(wait.start)
		wait.charge()
	}
	return credit, nil
}

// Ownership is transferred by CAS in acquireWithDispatch. A grant is never
// revoked on a window decrease, and no SQL or Redis lease is released here.
func (p *adaptiveDispatchCredit) release() {
	g, w := p.gate, p.wallet
	g.mu.Lock()
	w.active--
	w.lane.active--
	g.active--
	g.dropLocked(p.userID, w)
	g.pumpLocked()
	g.mu.Unlock()
	userSlotBatchCounters.dispatchActive.Add(-1)
}

func adaptiveDispatchWaitError(ctx, lifecycle context.Context) error {
	if err := adaptiveDispatchContextError(ctx, lifecycle); err != nil {
		return err
	}
	userSlotBatchCounters.dispatchQueueTimeout.Add(1)
	return errAdaptiveDispatchQueueTimeout
}

func adaptiveDispatchContextError(ctx, lifecycle context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if lifecycle.Err() != nil {
		return errUserSlotBatchStopped
	}
	return nil
}
