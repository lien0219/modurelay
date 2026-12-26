package service

import (
	"context"
	"errors"
	"math"
	"math/rand/v2"
	"strings"
	"sync/atomic"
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
	return ok && cfg.UsesDurableBalance()
}

func (s *BillingCacheService) usesReservedBalanceBatch(userID int64) bool {
	return s.cfg != nil && s.cfg.Billing.InflightReservation.ReservedUserBatchEnabled && userID > 0 && userID == s.cfg.Gateway.Admission.ReservedUserID
}

func (s *BillingCacheService) usesAdaptiveBalanceBatch() bool {
	return s.cfg != nil && s.cfg.Billing.InflightReservation.AdaptiveBatchEnabled
}

func (s *BillingCacheService) submitBalanceBatch(ctx context.Context, userID int64, item DurableBalanceBatchItem) (*durableBalanceBatchExecutor, bool, error) {
	if s.usesReservedBalanceBatch(userID) && s.reservedBalanceBatch != nil {
		allowed, err := s.reservedBalanceBatch.submit(ctx, item)
		return s.reservedBalanceBatch.durableBalanceBatchExecutor, allowed, err
	}
	if s.usesAdaptiveBalanceBatch() && s.adaptiveBalanceBatch != nil {
		allowed, err := s.adaptiveBalanceBatch.submit(ctx, userID, item)
		return s.adaptiveBalanceBatch.durableBalanceBatchExecutor, allowed, err
	}
	return nil, false, ErrBillingServiceUnavailable
}

func (s *BillingCacheService) reserveDurableBalance(ctx context.Context, userID int64, estimate float64, current *InflightReservation) (*InflightReservation, error) {
	if err := ctx.Err(); err != nil {
		return nil, ErrBillingServiceUnavailable.WithCause(err)
	}
	store, ok := s.admissionRepo.(DurableBalanceReservationStore)
	if !ok || s.durableBalanceAdmission == nil {
		return nil, ErrBillingServiceUnavailable
	}
	billingInflightCounters.attempts.Add(1)
	admissionStarted := time.Now()
	defer func() { billingInflightCounters.durationNanos.Add(uint64(time.Since(admissionStarted).Nanoseconds())) }()
	reserveCtx, cancel := context.WithTimeout(ctx, inflightReservationReserveTimeout)
	defer cancel()
	batched := current == nil && (s.usesReservedBalanceBatch(userID) || s.usesAdaptiveBalanceBatch())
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
	keyID, _ := ctx.Value(holdAPIKeyContextKey{}).(int64)
	clientID, _ := ctx.Value(ctxkey.ClientRequestID).(string)
	origin, _ := ctx.Value(holdOriginKey{}).(holdOrigin)
	item := DurableBalanceBatchItem{Model: origin.model, Route: origin.route, APIKeyID: keyID, ClientID: strings.TrimSpace(clientID), ReservationID: id, GatewayRequestID: gatewayRequestID, Amount: amount, MaxPendingAgeSeconds: DurableUsagePendingAgeLimit(ctx)}
	var allowed bool
	var err error
	if batched {
		var executor *durableBalanceBatchExecutor
		executor, allowed, err = s.submitBalanceBatch(reserveCtx, userID, item)
		if callerErr := reserveCtx.Err(); callerErr != nil {
			if allowed {
				// Cancellation raced the ownership handoff. The caller, not
				// the lane, now owns this confirmed non-dispatched hold.
				executor.releaseAbandoned(userID, []DurableBalanceBatchItem{item})
			}
			return nil, ErrBillingServiceUnavailable.WithCause(callerErr)
		}
	} else {
		minAmount := decimal.NewFromFloat(minimum).RoundCeil(UsageBillingMonetaryScale)
		allowed, err = s.writeDurableBalanceSingle(reserveCtx, store, userID, item, minAmount, current != nil)
	}
	heldOnly := errors.Is(err, ErrBalanceReserved)
	// Only completed admission decisions participate. Resize attempts belong
	// to the original request and must not count as further denials.
	if current == nil && s.pressure != nil {
		s.pressure.observe(userID, heldOnly, time.Now())
	}
	if heldOnly {
		billingInflightCounters.rejected.Add(1)
		return nil, ErrBalanceReserved
	}
	if billingInflightCounters.countStoreBusy(err) {
		return nil, ErrBillingAdmissionBusy
	}
	if err != nil {
		// A canceled pre-write lock handoff was not a failed store call.
		if errors.Is(err, ErrBillingServiceUnavailable) {
			return nil, err
		}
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
	r := &InflightReservation{proofKeys: item.proofKeys(), recovery: s.recovery, durable: store, userID: userID, requestID: id, amount: estimate, ttl: defaultInflightReservationTTL}
	if cfg, _ := s.inflightReservationConfig(); cfg.TTLSeconds > 0 {
		r.ttl = time.Duration(cfg.TTLSeconds) * time.Second // legacy key/sub scopes only
	}
	r.refs.Store(1)
	return r, nil
}

type holdOriginKey struct{}
type holdOrigin struct{ model, route string }

// Only route templates supplied by the handler, never the URL, query or body.
func WithHoldOrigin(ctx context.Context, model, route string) context.Context {
	return context.WithValue(ctx, holdOriginKey{}, holdOrigin{model, route})
}

func reserveOneBalance(ctx context.Context, store DurableBalanceReservationStore, userID int64, item DurableBalanceBatchItem, minimum decimal.Decimal, resize bool) (bool, error) {
	if primary, ok := store.(interface {
		ReserveDurableBalanceItem(context.Context, int64, DurableBalanceBatchItem, decimal.Decimal, bool) (bool, error)
	}); ok {
		return primary.ReserveDurableBalanceItem(ctx, userID, item, minimum, resize)
	}
	reserve := store.ReserveDurableBalance
	if detailed, ok := store.(interface {
		ReserveDurableBalanceDetailed(context.Context, int64, string, string, decimal.Decimal, decimal.Decimal, bool) (bool, error)
	}); ok {
		reserve = detailed.ReserveDurableBalanceDetailed
	}
	return reserve(ctx, userID, item.ReservationID, item.GatewayRequestID, item.Amount, minimum, resize)
}

func (s *BillingCacheService) writeDurableBalanceSingle(ctx context.Context, store DurableBalanceReservationStore, userID int64, item DurableBalanceBatchItem, minimum decimal.Decimal, resize bool) (bool, error) {
	allowed, err := reserveOneBalance(ctx, store, userID, item, minimum, resize)
	// Only an exact pre-write miss is retryable. The local permit stays
	// charged, but no PG connection is held during the short handoff.
	if err != ErrDurableBalanceWalletLockBusy || resize || !s.canRetryDurableWalletLock(ctx, userID) {
		return allowed, err
	}
	if err := waitForDurableWalletHandoff(ctx, 3*time.Millisecond, 2*time.Millisecond); err != nil {
		return false, ErrBillingServiceUnavailable.WithCause(err)
	}
	billingInflightCounters.walletRetryAttempts.Add(1)
	allowed, err = reserveOneBalance(ctx, store, userID, item, minimum, false)
	if allowed && err == nil {
		billingInflightCounters.walletRetryAdmitted.Add(1)
	}
	return allowed, err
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
	// A real upstream job exists even if its durable binding subsequently fails.
	r.dispatched.Store(true)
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

// Only this small receipt travels with detached work. Do not retain the
// reservation, request context or stream. Copying the ID is NOT a receipt.
type usageHoldHandoff struct {
	id        string
	persisted atomic.Bool
}

func CopyUsageBalanceReservation(parent, dst context.Context) context.Context {
	if parent == nil {
		return dst
	}
	if r := InflightReservationFromContext(parent); r.IsDurableBalance() {
		if r.handoff.Load() == nil {
			r.handoff.CompareAndSwap(nil, &usageHoldHandoff{id: r.requestID})
		}
		return context.WithValue(dst, usageBalanceReservationCtxKey{}, r.handoff.Load())
	}
	if v := parent.Value(usageBalanceReservationCtxKey{}); v != nil {
		return context.WithValue(dst, usageBalanceReservationCtxKey{}, v)
	}
	return dst
}

func usageBalanceReservationID(ctx context.Context) string {
	switch v := ctx.Value(usageBalanceReservationCtxKey{}).(type) {
	case *usageHoldHandoff:
		return v.id
	case string:
		return v // ID-only callers never acknowledge a handoff.
	}
	return ""
}

// This avoids a redundant terminal write; it cannot authorize a release or
// acknowledge a stream. The caller must have committed the matching claim,
// zero-cost review event or durable settlement job first.
func confirmHoldPersistence(ctx context.Context, id string) {
	if receipt, _ := ctx.Value(usageBalanceReservationCtxKey{}).(*usageHoldHandoff); receipt != nil && id != "" && receipt.id == id {
		receipt.persisted.Store(true)
	}
}
