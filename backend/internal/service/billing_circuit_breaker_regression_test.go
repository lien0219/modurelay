//go:build unit

package service

import (
	"context"
	"errors"
	"math"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

type callerCancelBalanceRepo struct {
	mockUserRepo
	cancel context.CancelFunc
}

func (r *callerCancelBalanceRepo) GetBalance(context.Context, int64) (float64, error) {
	if r.cancel != nil {
		r.cancel()
		// Drivers can report a query error rather than wrapping context.Canceled.
		return 0, errors.New("test driver: query interrupted")
	}
	return 2, nil
}

func TestBillingBreakerDoesNotTreatCallerCancellationAsDependencyFailure(t *testing.T) {
	for _, halfOpen := range []bool{false, true} {
		name := "closed"
		if halfOpen {
			name = "half-open"
		}
		t.Run(name, func(t *testing.T) {
			primary := &callerCancelBalanceRepo{}
			svc := newBalanceInvalidationRegressionService(t, nil, primary)
			svc.circuitBreaker = newBillingCircuitBreaker(config.CircuitBreakerConfig{
				Enabled: true, FailureThreshold: 5, ResetTimeoutSeconds: 30, HalfOpenRequests: 1,
			})
			if halfOpen {
				svc.circuitBreaker.state = billingCircuitHalfOpen
				svc.circuitBreaker.halfOpenRemaining = 1
			}
			for i := 0; i < 5; i++ {
				ctx, cancel := context.WithCancel(context.Background())
				primary.cancel = cancel
				err := svc.CheckBillingEligibility(ctx, &User{ID: 42}, nil, nil, nil, "")
				cancel()
				require.Error(t, err)
			}
			primary.cancel = nil
			require.NoError(t, svc.CheckBillingEligibility(context.Background(), &User{ID: 43}, nil, nil, nil, ""),
				"caller cancellation must not open the circuit or exhaust its probes")
		})
	}
}

type invalidPrimaryBalanceRepo struct{ mockUserRepo }

func (*invalidPrimaryBalanceRepo) GetBalance(_ context.Context, userID int64) (float64, error) {
	if userID == 42 {
		return math.NaN(), nil
	}
	return 1, nil
}

func TestBillingBreakerDoesNotTreatInvalidWalletAsDependencyFailure(t *testing.T) {
	svc := newBalanceInvalidationRegressionService(t, nil, &invalidPrimaryBalanceRepo{})
	svc.circuitBreaker = newBillingCircuitBreaker(config.CircuitBreakerConfig{Enabled: true, FailureThreshold: 1, HalfOpenRequests: 1})
	ctx := context.Background()
	for range 3 {
		err := svc.CheckBillingEligibility(ctx, &User{ID: 42}, nil, nil, nil, "")
		require.ErrorIs(t, err, ErrBillingServiceUnavailable)
		require.ErrorContains(t, err, "invalid user balance")
	}
	require.NoError(t, svc.CheckBillingEligibility(ctx, &User{ID: 43}, nil, nil, nil, ""),
		"one malformed wallet is not a PostgreSQL outage")
}

func TestBillingBreakerStillTripsOnDependencyTimeoutWithLiveCaller(t *testing.T) {
	svc := newBalanceInvalidationRegressionService(t, nil, &admissionBalanceRepoStub{err: context.DeadlineExceeded})
	svc.circuitBreaker = newBillingCircuitBreaker(config.CircuitBreakerConfig{Enabled: true, FailureThreshold: 2, ResetTimeoutSeconds: 30, HalfOpenRequests: 1})
	for i := 0; i < 2; i++ {
		err := svc.CheckBillingEligibility(context.Background(), &User{ID: 42}, nil, nil, nil, "")
		require.ErrorIs(t, err, context.DeadlineExceeded)
	}
	err := svc.CheckBillingEligibility(context.Background(), &User{ID: 43}, nil, nil, nil, "")
	require.ErrorIs(t, err, ErrBillingServiceUnavailable)
	require.NotErrorIs(t, err, context.DeadlineExceeded, "the third check was stopped before reaching the dependency")
}

func TestBillingBreakerStaleProbeCannotChangeNewGeneration(t *testing.T) {
	b := newBillingCircuitBreaker(config.CircuitBreakerConfig{Enabled: true, FailureThreshold: 1, HalfOpenRequests: 2})
	live := context.Background()
	old, err := b.begin(live)
	require.NoError(t, err)
	failed, err := b.begin(live)
	require.NoError(t, err)
	failed.finish(errors.New("primary failed"), nil)
	old.finish(nil, nil)
	require.Equal(t, billingCircuitOpen, b.state)

	b.openedAt = b.openedAt.Add(-b.resetTimeout)
	probe, err := b.begin(live)
	require.NoError(t, err)
	lateProbe, err := b.begin(live)
	require.NoError(t, err)
	probe.finish(nil, nil)
	lateProbe.finish(errors.New("stale timeout"), nil)
	require.Equal(t, billingCircuitClosed, b.state)
	require.Zero(t, b.failures)
}

type canceledSubscriptionQuery struct {
	UserSubscriptionRepository
	cancel context.CancelFunc
}

func (q *canceledSubscriptionQuery) GetActiveByUserIDAndGroupID(context.Context, int64, int64) (*UserSubscription, error) {
	q.cancel()
	return nil, errors.New("driver returned a non-context error after the caller left")
}

func TestBillingBreakerSubscriptionCancellationDoesNotBlockBalances(t *testing.T) {
	svc := newBalanceInvalidationRegressionService(t, nil, &admissionBalanceRepoStub{balance: 1})
	svc.circuitBreaker = newBillingCircuitBreaker(config.CircuitBreakerConfig{Enabled: true, FailureThreshold: 1, HalfOpenRequests: 1})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	svc.subRepo = &canceledSubscriptionQuery{cancel: cancel}
	err := svc.checkSubscriptionEligibility(ctx, 42, &Group{ID: 2}, &UserSubscription{})
	require.ErrorIs(t, err, context.Canceled)
	require.NoError(t, svc.checkBalanceEligibility(context.Background(), 43))
}
