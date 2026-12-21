package service

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
)

const (
	adaptiveDispatchQueueBudget = 250 * time.Millisecond
	adaptiveUserSlotQueueWait   = 100 * time.Millisecond
	// An eligible request may wait behind another wallet transaction. Keep
	// early checks short without dropping its hold at the read-stage limit.
	adaptiveWalletHoldQueueWait = 200 * time.Millisecond
)

// A nil gate (e.g. a subscription sharing Redis batching) keeps the old
// bounds. Only authenticated balance requests carry the configured gate.
func (g *adaptiveDispatchGate) queueWaits() config.AdaptiveAdmissionWaits {
	if g != nil && g.waits.Total > 0 {
		return g.waits
	}
	return config.AdaptiveAdmissionWaits{
		Dispatch: adaptiveDispatchFrontWait, UserSlot: adaptiveUserSlotQueueWait,
		Eligibility: durableBalanceBatchQueueWait, Hold: adaptiveWalletHoldQueueWait, Total: adaptiveDispatchQueueBudget,
	}
}

type adaptiveAdmissionQueueBudgetKey struct{}

type adaptiveAdmissionState struct {
	spent atomic.Int64
	// Bound to the authenticated balance user on supported text routes.
	gate   *adaptiveDispatchGate
	userID int64
	credit atomic.Pointer[adaptiveDispatchCredit]
}

func adaptiveAdmissionFrom(ctx context.Context) *adaptiveAdmissionState {
	state, _ := ctx.Value(adaptiveAdmissionQueueBudgetKey{}).(*adaptiveAdmissionState)
	return state
}

// WithAdaptiveAdmissionQueueBudget applies one cumulative queueing allowance
// to local pacing, Redis acquire, wallet read and first hold on the text route.
// It never changes the request context's cancellation or any dependency I/O
// deadline. Quota polling, SSE and settlement retain their existing bounds.
func (s *BillingCacheService) WithAdaptiveAdmissionQueueBudget(ctx context.Context, key *APIKey) (context.Context, bool) {
	if s == nil || s.cfg == nil || !s.cfg.Gateway.Admission.AdaptiveUserSlotBatchEnabled ||
		s.adaptiveBalanceBatch == nil || !s.DurableBalanceReservationEnabled() {
		return ctx, false
	}
	if adaptiveAdmissionFrom(ctx) != nil {
		return ctx, true
	}
	state := &adaptiveAdmissionState{}
	if key != nil && key.User != nil && key.User.ID > 0 && s.cfg.RunMode != config.RunModeSimple &&
		(key.Group == nil || !key.Group.IsSubscriptionType()) {
		state.gate, state.userID = s.adaptiveBalanceBatch.dispatch, key.User.ID
	}
	return context.WithValue(ctx, adaptiveAdmissionQueueBudgetKey{}, state), true
}

// ReleaseAdaptiveAdmissionCredit ends local pacing after the first hold
// attempt. It does not release the Redis request slot or any balance hold.
// Slot cleanup also returns its own exact credit if billing never ran.
func ReleaseAdaptiveAdmissionCredit(ctx context.Context) {
	if state := adaptiveAdmissionFrom(ctx); state != nil {
		if credit := state.credit.Swap(nil); credit != nil {
			credit.release()
		}
	}
}

type adaptiveAdmissionWait struct {
	start, until time.Time
	shared       *atomic.Int64
	waited       time.Duration // worker sets before sending the unbuffered result
}

func startAdaptiveAdmissionWait(ctx context.Context, budget time.Duration) adaptiveAdmissionWait {
	started := time.Now()
	var spent *atomic.Int64
	if state := adaptiveAdmissionFrom(ctx); state != nil {
		spent = &state.spent
		budget = min(budget, state.gate.queueWaits().Total-time.Duration(spent.Load()))
	}
	if budget < 0 {
		budget = 0
	}
	return adaptiveAdmissionWait{start: started, until: started.Add(budget), shared: spent}
}

func (w *adaptiveAdmissionWait) duration(fallback time.Duration) time.Duration {
	if w.until.IsZero() {
		return fallback // reserved-tenant path, not part of the adaptive budget
	}
	if remaining := time.Until(w.until); remaining > 0 {
		return remaining
	}
	return 0
}

func (w *adaptiveAdmissionWait) claim(ownership *atomic.Bool) bool {
	if w.until.IsZero() {
		return ownership.CompareAndSwap(false, true)
	}
	now := time.Now()
	// Don't start an already-expired item even if its timer has not won the
	// race to run. Leave the timeout owner to report the queue rejection.
	if !now.Before(w.until) || !ownership.CompareAndSwap(false, true) {
		return false
	}
	w.waited = now.Sub(w.start)
	return true
}

func (w *adaptiveAdmissionWait) charge() {
	if w.shared != nil {
		w.shared.Add(int64(w.waited))
	}
}
