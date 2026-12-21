package service

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"golang.org/x/sync/semaphore"
)

const adaptiveDispatchFrontWait = 200 * time.Millisecond

var (
	errAdaptiveDispatchQueueFull    = fmt.Errorf("%w: billing handoff buffer full", ErrUserSlotBatchBusy)
	errAdaptiveDispatchQueueTimeout = fmt.Errorf("%w: billing handoff wait expired", ErrUserSlotBatchBusy)
)

// This is local pacing credit, NOT a Redis slot, a SQL permit, or a wallet
// reservation. It moves bounded waiting before Redis so a Redis burst cannot
// flood balance reads and writes. Other endpoints still use their own bounds.
// The two semaphores are acquired in the same order by all requests; waiting
// holds no dependency connections and never occupies a batch worker.
type adaptiveDispatchGate struct {
	waits                                  config.AdaptiveAdmissionWaits
	instance                               *semaphore.Weighted
	walletActive                           int64
	instanceOutstanding, walletOutstanding int
	mu                                     sync.Mutex
	outstanding                            int
	wallets                                map[int64]*adaptiveDispatchWallet
}

type adaptiveDispatchWallet struct {
	active *semaphore.Weighted
	refs   int // waiting or holding a credit; protects the identity of active
}

func newAdaptiveDispatchGate(redisDepth, billingDepth int) *adaptiveDispatchGate {
	// Do not raise either downstream queue bound. Spare room remains for
	// non-enrolled routes, other tenants, and holds following eligibility.
	active := min(redisDepth, billingDepth) / 2
	// A busy user can keep both stages fed, but cannot take the last
	// quarter of either tenant's queue or the instance's active credit.
	perUserPending := adaptiveAdmissionPendingPerUser(min(redisDepth, billingDepth))
	perWallet := min(3*active/4, 3*perUserPending/4)
	return &adaptiveDispatchGate{
		instance: semaphore.NewWeighted(int64(active)), walletActive: int64(perWallet),
		instanceOutstanding: redisDepth, walletOutstanding: min(512, redisDepth/2),
		wallets: make(map[int64]*adaptiveDispatchWallet),
	}
}

func (g *adaptiveDispatchGate) retain(userID int64, entitlement int) *adaptiveDispatchWallet {
	// A small limit keeps a short burst allowance without implying that Redis
	// will grant more than the user's actual concurrent entitlement.
	limit := min(g.walletOutstanding, max(UserSlotBatchMaxItems, entitlement))
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.outstanding >= g.instanceOutstanding {
		return nil
	}
	wallet := g.wallets[userID]
	if wallet == nil {
		wallet = &adaptiveDispatchWallet{active: semaphore.NewWeighted(g.walletActive)}
		g.wallets[userID] = wallet
	} else if wallet.refs >= limit {
		return nil
	}
	g.outstanding++
	wallet.refs++
	return wallet
}

func (g *adaptiveDispatchGate) drop(userID int64, wallet *adaptiveDispatchWallet) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.outstanding--
	wallet.refs--
	if wallet.refs == 0 {
		delete(g.wallets, userID)
	}
}

type adaptiveDispatchCredit struct {
	gate   *adaptiveDispatchGate
	wallet *adaptiveDispatchWallet
	userID int64
}

// A credit is either owned by the slot attempt, or transferred to the HTTP
// context. The transfer's CAS ensures that reserve completion and handler
// cleanup never return it twice.
func (p *adaptiveDispatchCredit) release() {
	p.gate.instance.Release(1)
	p.wallet.active.Release(1)
	p.gate.drop(p.userID, p.wallet)
	userSlotBatchCounters.dispatchActive.Add(-1)
}

func (g *adaptiveDispatchGate) take(ctx, lifecycle context.Context, userID int64, entitlement int) (*adaptiveDispatchCredit, error) {
	if err := adaptiveDispatchContextError(ctx, lifecycle); err != nil {
		return nil, err
	}
	wallet := g.retain(userID, entitlement)
	if wallet == nil {
		userSlotBatchCounters.dispatchQueueFull.Add(1)
		return nil, errAdaptiveDispatchQueueFull
	}
	if wallet.active.TryAcquire(1) {
		if g.instance.TryAcquire(1) {
			if err := adaptiveDispatchContextError(ctx, lifecycle); err != nil {
				g.instance.Release(1)
				wallet.active.Release(1)
				g.drop(userID, wallet)
				return nil, err
			}
			return g.credit(userID, wallet), nil
		}
		wallet.active.Release(1)
	}

	if err := g.await(ctx, lifecycle, wallet); err != nil {
		g.drop(userID, wallet)
		return nil, err
	}
	return g.credit(userID, wallet), nil
}

func (g *adaptiveDispatchGate) credit(userID int64, wallet *adaptiveDispatchWallet) *adaptiveDispatchCredit {
	userSlotBatchCounters.dispatchActive.Add(1)
	return &adaptiveDispatchCredit{gate: g, wallet: wallet, userID: userID}
}

func (g *adaptiveDispatchGate) await(ctx, lifecycle context.Context, wallet *adaptiveDispatchWallet) error {
	wait := startAdaptiveAdmissionWait(ctx, g.queueWaits().Dispatch)
	waitCtx, cancel := context.WithDeadline(ctx, wait.until)
	defer cancel()
	stop := context.AfterFunc(lifecycle, cancel)
	defer stop()
	userSlotBatchCounters.dispatchWaiting.Add(1)
	defer func() {
		userSlotBatchCounters.dispatchWaiting.Add(-1)
		ObserveDurableBalanceAdmission(durableBalanceDispatchQueue, time.Since(wait.start))
	}()

	if err := wallet.active.Acquire(waitCtx, 1); err != nil {
		return adaptiveDispatchWaitError(ctx, lifecycle)
	}
	if err := g.instance.Acquire(waitCtx, 1); err != nil {
		wallet.active.Release(1)
		return adaptiveDispatchWaitError(ctx, lifecycle)
	}
	now := time.Now()
	if waitCtx.Err() != nil || lifecycle.Err() != nil || !now.Before(wait.until) {
		g.instance.Release(1)
		wallet.active.Release(1)
		return adaptiveDispatchWaitError(ctx, lifecycle)
	}
	wait.waited = now.Sub(wait.start)
	wait.charge() // this wait consumes the existing request's queue budget
	return nil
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
