package service

import (
	"context"
	"sync/atomic"
	"time"
)

const (
	adaptiveDispatchQueueBudget = 250 * time.Millisecond
	adaptiveUserSlotQueueWait   = 100 * time.Millisecond
	// An eligible request may wait behind another wallet transaction. Keep
	// early checks short without dropping its hold at the read-stage limit.
	adaptiveWalletHoldQueueWait = 200 * time.Millisecond
)

type adaptiveAdmissionQueueBudgetKey struct{}

// WithAdaptiveAdmissionQueueBudget applies one cumulative queueing allowance
// to the adaptive Redis acquire, wallet read and first hold on the text route.
// It never changes the request context's cancellation or any dependency I/O
// deadline. Quota polling, SSE and settlement retain their existing bounds.
func (s *BillingCacheService) WithAdaptiveAdmissionQueueBudget(ctx context.Context) (context.Context, bool) {
	if s == nil || s.cfg == nil || !s.cfg.Gateway.Admission.AdaptiveUserSlotBatchEnabled ||
		s.adaptiveBalanceBatch == nil || !s.DurableBalanceReservationEnabled() {
		return ctx, false
	}
	if adaptiveAdmissionQueueBudget(ctx) != nil {
		return ctx, true
	}
	return context.WithValue(ctx, adaptiveAdmissionQueueBudgetKey{}, &atomic.Int64{}), true
}

func adaptiveAdmissionQueueBudget(ctx context.Context) *atomic.Int64 {
	spent, _ := ctx.Value(adaptiveAdmissionQueueBudgetKey{}).(*atomic.Int64)
	return spent
}

type adaptiveAdmissionWait struct {
	start, until time.Time
	shared       *atomic.Int64
	waited       time.Duration // worker sets before sending the unbuffered result
}

func startAdaptiveAdmissionWait(ctx context.Context, budget time.Duration) adaptiveAdmissionWait {
	started := time.Now()
	spent := adaptiveAdmissionQueueBudget(ctx)
	if spent != nil {
		budget = min(budget, adaptiveDispatchQueueBudget-time.Duration(spent.Load()))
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
