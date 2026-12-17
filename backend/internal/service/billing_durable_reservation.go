package service

import (
	"context"
	"errors"
	"math"
	"math/rand/v2"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Implemented only by the primary repository. A protected request must never
// fall back to the display balance or to a new/empty Redis reservation set.
// Return ErrDurableBalanceWalletLockBusy only before any hold write was attempted.
type DurableBalanceReservationStore interface {
	ReserveDurableBalance(ctx context.Context, userID int64, id, gatewayRequestID string, amount, minimum decimal.Decimal, resize bool) (bool, error)
	ReleaseDurableBalance(ctx context.Context, userID int64, id string) error
}

func (s *BillingCacheService) DurableBalanceReservationEnabled() bool {
	cfg, ok := s.inflightReservationConfig()
	return ok && (cfg.EnforceBalanceLimitOnFirstReservation || cfg.AggregateCounterEnabled)
}

func (s *BillingCacheService) usesReservedBalanceBatch(userID int64) bool {
	return s.cfg != nil && s.cfg.Billing.InflightReservation.ReservedUserBatchEnabled && userID > 0 && userID == s.cfg.Gateway.Admission.ReservedUserID
}

func (s *BillingCacheService) reserveDurableBalance(ctx context.Context, userID int64, estimate float64, current *InflightReservation) (*InflightReservation, error) {
	if err := ctx.Err(); err != nil {
		return nil, ErrBillingServiceUnavailable.WithCause(err)
	}
	store, ok := s.userRepo.(DurableBalanceReservationStore)
	if !ok || s.durableBalanceAdmission == nil {
		return nil, ErrBillingServiceUnavailable
	}
	billingInflightCounters.attempts.Add(1)
	admissionStarted := time.Now()
	defer func() { billingInflightCounters.durationNanos.Add(uint64(time.Since(admissionStarted).Nanoseconds())) }()
	reserveCtx, cancel := context.WithTimeout(ctx, inflightReservationReserveTimeout)
	defer cancel()
	batched := current == nil && s.usesReservedBalanceBatch(userID)
	if !batched {
		permit, err := s.acquireDurableBalanceAdmission(reserveCtx, userID)
		if err != nil {
			return nil, err
		}
		defer permit.release()
	}
	minimum := s.minimumBalanceReserve()
	if math.IsNaN(minimum) || math.IsInf(minimum, 0) {
		return nil, ErrBillingServiceUnavailable
	}

	var id string
	if current != nil {
		id = current.requestID
	} else {
		id = uuid.NewString()
	}
	gatewayRequestID, _ := ctx.Value(ctxkey.RequestID).(string)
	amount := decimal.NewFromFloat(estimate).RoundCeil(UsageBillingMonetaryScale)
	var allowed bool
	var err error
	if batched {
		allowed, err = s.reservedBalanceBatch.submit(reserveCtx, DurableBalanceBatchItem{
			ReservationID: id, GatewayRequestID: gatewayRequestID, Amount: amount, MaxPendingAgeSeconds: DurableUsagePendingAgeLimit(ctx),
		})
		if callerErr := reserveCtx.Err(); callerErr != nil {
			if allowed {
				// Cancellation raced the ownership handoff. The caller, not
				// the lane, now owns this confirmed non-dispatched hold.
				s.reservedBalanceBatch.releaseAbandoned([]string{id})
			}
			return nil, ErrBillingServiceUnavailable.WithCause(callerErr)
		}
	} else {
		minAmount := decimal.NewFromFloat(minimum).RoundCeil(UsageBillingMonetaryScale)
		allowed, err = store.ReserveDurableBalance(reserveCtx, userID, id, gatewayRequestID, amount, minAmount, current != nil)
		// Exact store sentinel: this miss occurred before any hold write.
		// Do not retry an unknown error even if a wrapper mentions this cause.
		// The local permit stays charged, but PostgreSQL has no transaction or
		// connection allocated to this request during the short handoff.
		if err == ErrDurableBalanceWalletLockBusy && current == nil && s.canRetryDurableWalletLock(reserveCtx, userID) {
			if err := waitForDurableWalletHandoff(reserveCtx, 3*time.Millisecond, 2*time.Millisecond); err != nil {
				return nil, ErrBillingServiceUnavailable.WithCause(err)
			}
			billingInflightCounters.walletRetryAttempts.Add(1)
			allowed, err = store.ReserveDurableBalance(reserveCtx, userID, id, gatewayRequestID, amount, minAmount, false)
			if allowed && err == nil {
				billingInflightCounters.walletRetryAdmitted.Add(1)
			}
		}
	}
	if billingInflightCounters.countStoreBusy(err) {
		return nil, ErrBillingAdmissionBusy
	}
	if err != nil {
		if n := billingInflightCounters.storeErrors.Add(1); n == 1 || n%1000 == 0 {
			logger.LegacyPrintf("service.billing_cache", "durable balance reservation failed (user_id=%d reservation_id=%s count=%d): %v", userID, id, n, err)
		}
		return nil, ErrBillingServiceUnavailable.WithCause(err)
	}
	if !allowed {
		billingInflightCounters.rejected.Add(1)
		return nil, ErrInsufficientBalance
	}
	billingInflightCounters.admitted.Add(1)
	if current != nil {
		// Only the serial Gemini create handler changes the reservation amount,
		// before it hands the reservation off to a usage task.
		current.amount = estimate
		return current, nil
	}
	r := &InflightReservation{durable: store, userID: userID, requestID: id, amount: estimate, ttl: defaultInflightReservationTTL}
	if cfg, _ := s.inflightReservationConfig(); cfg.TTLSeconds > 0 {
		r.ttl = time.Duration(cfg.TTLSeconds) * time.Second // legacy key/sub scopes only
	}
	r.refs.Store(1)
	return r, nil
}

func (s *BillingCacheService) canRetryDurableWalletLock(ctx context.Context, userID int64) bool {
	return s.cfg != nil && s.cfg.Deployment.IsCluster() && userID != s.cfg.Gateway.Admission.ReservedUserID && DurableUsageCaptureRequested(ctx)
}

func waitForDurableWalletHandoff(ctx context.Context, base, jitter time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	// Spread short collisions across instances. Preserve the existing
	// admission deadline and never restart a write that might have committed.
	timer := time.NewTimer(base + time.Duration(rand.Int64N(int64(jitter))))
	defer timer.Stop()
	select {
	case <-timer.C:
		return ctx.Err()
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *InflightReservation) IsDurableBalance() bool { return r != nil && r.durable != nil }

// MarkInflightBalanceDispatched is called before a billable operation could
// reach the upstream. After that boundary a generic handler/task return,
// client disconnect, or TTL can never free durable funds.
func MarkInflightBalanceDispatched(ctx context.Context) {
	if r := InflightReservationFromContext(ctx); r.IsDurableBalance() {
		r.dispatched.Store(true)
	}
}

// BindDeferredVideoReservation makes a job's hold discoverable by any pod
// when the job later produces a charge. A failed/ambiguous bind never frees it.
func BindDeferredVideoReservation(ctx context.Context, apiKeyID int64, taskID string) error {
	r := InflightReservationFromContext(ctx)
	if !r.IsDurableBalance() {
		return nil
	}
	store, ok := r.durable.(interface {
		BindDeferredVideoReservation(context.Context, int64, string, int64, string) error
	})
	if !ok {
		return errors.New("primary store cannot bind a deferred video reservation")
	}
	bounded, cancel := context.WithTimeout(context.WithoutCancel(ctx), inflightReservationReserveTimeout)
	defer cancel()
	return store.BindDeferredVideoReservation(bounded, r.userID, r.requestID, apiKeyID, StableGrokVideoBillingRequestID(taskID))
}

type usageBalanceReservationCtxKey struct{}

// CopyUsageBalanceReservation only carries the server-generated hold identity,
// rather than retaining the entire request/stream context in the task queue.
func CopyUsageBalanceReservation(parent, dst context.Context) context.Context {
	if parent == nil {
		return dst
	}
	if r := InflightReservationFromContext(parent); r.IsDurableBalance() {
		return context.WithValue(dst, usageBalanceReservationCtxKey{}, r.requestID)
	}
	if id, _ := parent.Value(usageBalanceReservationCtxKey{}).(string); id != "" {
		return context.WithValue(dst, usageBalanceReservationCtxKey{}, id)
	}
	return dst
}

func usageBalanceReservationID(ctx context.Context) string {
	id, _ := ctx.Value(usageBalanceReservationCtxKey{}).(string)
	return id
}
