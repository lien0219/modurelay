package service

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

// No Redis, network, or timing assumptions about the size of a 1ms window.
// Tests gate the worker with a first operation until concurrent work is queued.
type reservedBalanceBatchStoreProbe struct {
	UserRepository
	regularReads atomic.Int64
	regularHolds atomic.Int64
	batchWrites  atomic.Int64
	getBalance   func(context.Context, int64) (float64, error)
	beforeWrite  func()
	write        func(context.Context, []DurableBalanceBatchItem) ([]DurableBalanceBatchDecision, error)
	release      func(context.Context, []string) error
}

func (p *reservedBalanceBatchStoreProbe) GetBalance(ctx context.Context, userID int64) (float64, error) {
	if userID != 42 {
		p.regularReads.Add(1)
	}
	if p.getBalance != nil {
		return p.getBalance(ctx, userID)
	}
	return 10, nil
}

func (p *reservedBalanceBatchStoreProbe) ReserveDurableBalance(context.Context, int64, string, string, decimal.Decimal, decimal.Decimal, bool) (bool, error) {
	p.regularHolds.Add(1)
	if p.beforeWrite != nil {
		p.beforeWrite()
	}
	return true, nil
}

func (p *reservedBalanceBatchStoreProbe) ReleaseDurableBalance(context.Context, int64, string) error {
	return nil
}

func (p *reservedBalanceBatchStoreProbe) ReserveDurableBalanceBatch(ctx context.Context, _ int64, _ decimal.Decimal, items []DurableBalanceBatchItem) ([]DurableBalanceBatchDecision, error) {
	p.batchWrites.Add(1)
	if p.beforeWrite != nil {
		p.beforeWrite()
	}
	if p.write != nil {
		return p.write(ctx, items)
	}
	return allowReservedBatch(items), nil
}

func (p *reservedBalanceBatchStoreProbe) ReleaseDurableBalanceBatch(ctx context.Context, _ int64, ids []string) error {
	if p.release != nil {
		return p.release(ctx, ids)
	}
	return nil
}

func allowReservedBatch(items []DurableBalanceBatchItem) []DurableBalanceBatchDecision {
	out := make([]DurableBalanceBatchDecision, len(items))
	for i := range out {
		out[i] = DurableBalanceBatchAdmitted
	}
	return out
}

func newReservedBatchProbe(t *testing.T, p *reservedBalanceBatchStoreProbe, depth int) *BillingCacheService {
	t.Helper()
	cfg := &config.Config{Deployment: config.DeploymentConfig{Profile: config.DeploymentProfileCluster}}
	cfg.Database.MaxOpenConns = 16
	cfg.Gateway.Admission = config.GatewayAdmissionConfig{Enabled: true, ReservedUserID: 42, InstanceReservedLimit: depth}
	cfg.Billing.InflightReservation = config.InflightReservationConfig{Enabled: true, EnforceBalanceLimitOnFirstReservation: true, ReservedUserBatchEnabled: true}
	cfg.Billing.CircuitBreaker = config.CircuitBreakerConfig{Enabled: true, FailureThreshold: 4, ResetTimeoutSeconds: 30, HalfOpenRequests: 1}
	svc := NewBillingCacheService(nil, p, nil, nil, nil, nil, cfg, nil)
	t.Cleanup(svc.Stop)
	return svc
}

func awaitReservedBatch[T any](t *testing.T, ctx context.Context, ch <-chan T) T {
	t.Helper()
	select {
	case value := <-ch:
		return value
	case <-ctx.Done():
		t.Fatal("timed out waiting for reserved balance batch")
		var zero T
		return zero
	}
}

func TestReservedBalanceBatchCoalescesEligibilityWithoutCachingResults(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	started, proceed := make(chan struct{}), make(chan struct{})
	var reads atomic.Int64
	p := &reservedBalanceBatchStoreProbe{getBalance: func(dependency context.Context, userID int64) (float64, error) {
		if userID != 42 {
			return 10, nil
		}
		n := reads.Add(1)
		if n == 1 {
			close(started)
			select {
			case <-proceed:
			case <-dependency.Done():
				return 0, dependency.Err()
			}
		}
		if n > 2 {
			return 0, nil
		}
		return 10, nil
	}}
	svc := newReservedBatchProbe(t, p, 64)
	user := &User{ID: 42}
	const followers = 24
	results := make(chan error, followers+1)
	check := func() { results <- svc.CheckBillingEligibility(ctx, user, nil, nil, nil, "") }
	go check()
	awaitReservedBatch(t, ctx, started)
	for range followers {
		go check()
	}
	require.Eventually(t, func() bool { return len(svc.reservedBalanceBatch.reads) == followers }, time.Second, time.Millisecond)
	require.NoError(t, svc.CheckBillingEligibility(ctx, &User{ID: 43}, nil, nil, nil, ""))
	close(proceed)
	for range followers + 1 {
		require.NoError(t, awaitReservedBatch(t, ctx, results))
	}
	require.EqualValues(t, 2, reads.Load())
	require.EqualValues(t, 1, p.regularReads.Load())
	require.ErrorIs(t, svc.CheckBillingEligibility(ctx, user, nil, nil, nil, ""), ErrInsufficientBalance, "new groups re-read the writer")
}

func TestReservedBalanceBatchBoundsQueueAndLeavesOtherUsersUnblocked(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	started, proceed := make(chan struct{}), make(chan struct{})
	var mu sync.Mutex
	var sizes []int
	p := &reservedBalanceBatchStoreProbe{write: func(dependency context.Context, items []DurableBalanceBatchItem) ([]DurableBalanceBatchDecision, error) {
		mu.Lock()
		sizes = append(sizes, len(items))
		first := len(sizes) == 1
		mu.Unlock()
		if first {
			close(started)
			select {
			case <-proceed:
			case <-dependency.Done():
				return nil, dependency.Err()
			}
		}
		return allowReservedBatch(items), nil
	}}
	svc := newReservedBatchProbe(t, p, 4)
	user := &User{ID: 42}
	results := make(chan error, 5)
	reserve := func() { r, err := svc.ReserveInflight(ctx, user, nil, nil, .1); r.HandlerDone(); results <- err }
	go reserve()
	awaitReservedBatch(t, ctx, started)
	for range 4 {
		go reserve()
	}
	require.Eventually(t, func() bool { return len(svc.reservedBalanceBatch.holds) == 4 }, time.Second, time.Millisecond)
	_, err := svc.ReserveInflight(ctx, user, nil, nil, .1)
	require.ErrorIs(t, err, ErrBillingAdmissionBusy)
	other, err := svc.ReserveInflight(ctx, &User{ID: 43}, nil, nil, .1)
	require.NoError(t, err)
	other.HandlerDone()
	require.EqualValues(t, 1, p.regularHolds.Load())
	close(proceed)
	for range 5 {
		require.NoError(t, awaitReservedBatch(t, ctx, results))
	}
	mu.Lock()
	defer mu.Unlock()
	require.Equal(t, []int{1, 4}, sizes)
}

func TestReservedBalanceBatchReturnsOnlyConfirmedUndeliveredHolds(t *testing.T) {
	for _, commitKnown := range []bool{true, false} {
		t.Run(fmt.Sprintf("commit_known_%t", commitKnown), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			aborted, cancelCall := context.WithCancel(ctx)
			defer cancelCall()
			started := make(chan string, 1)
			finish := make(chan struct{})
			returned := make(chan []string, 2)
			firstDone := make(chan struct{})
			var first atomic.Bool
			p := &reservedBalanceBatchStoreProbe{
				write: func(dependency context.Context, items []DurableBalanceBatchItem) ([]DurableBalanceBatchDecision, error) {
					if first.CompareAndSwap(false, true) {
						started <- items[0].ReservationID
						defer close(firstDone)
						select {
						case <-finish:
						case <-dependency.Done():
							return nil, dependency.Err()
						}
						if !commitKnown {
							return allowReservedBatch(items), errors.New("commit acknowledgement lost")
						}
					}
					return allowReservedBatch(items), nil
				},
				release: func(_ context.Context, ids []string) error { returned <- ids; return nil },
			}
			svc := newReservedBatchProbe(t, p, 4)
			result := make(chan error, 1)
			user := &User{ID: 42}
			go func() {
				r, err := svc.ReserveInflight(aborted, user, nil, nil, .1)
				if r != nil {
					result <- errors.New("canceled caller acquired a hold")
					return
				}
				result <- err
			}()
			id := awaitReservedBatch(t, ctx, started)
			cancelCall()
			require.ErrorIs(t, awaitReservedBatch(t, ctx, result), context.Canceled)
			close(finish)
			awaitReservedBatch(t, ctx, firstDone)
			// The next successful operation cannot pass the first until its
			// worker has already attempted the authoritative cleanup decision.
			next, err := svc.ReserveInflight(ctx, user, nil, nil, .1)
			require.NoError(t, err)
			next.HandlerDone()
			if commitKnown {
				require.Equal(t, []string{id}, awaitReservedBatch(t, ctx, returned))
			} else {
				require.Empty(t, returned, "never release after ambiguous commit, even if the store returned decision data")
			}
		})
	}
}

func TestReservedBalanceBatchExpiredQueueItemNeverWrites(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	started, unblock := make(chan struct{}), make(chan struct{})
	var first atomic.Bool
	var processed atomic.Int64
	p := &reservedBalanceBatchStoreProbe{write: func(dependency context.Context, items []DurableBalanceBatchItem) ([]DurableBalanceBatchDecision, error) {
		processed.Add(int64(len(items)))
		if first.CompareAndSwap(false, true) {
			close(started)
			select {
			case <-unblock:
			case <-dependency.Done():
				return nil, dependency.Err()
			}
		}
		return allowReservedBatch(items), nil
	}}
	svc := newReservedBatchProbe(t, p, 2)
	user := &User{ID: 42}
	result := make(chan error, 1)
	go func() { r, err := svc.ReserveInflight(ctx, user, nil, nil, .1); r.HandlerDone(); result <- err }()
	awaitReservedBatch(t, ctx, started)
	const queueBusyMetric = "modurelay_billing_inflight_reservation_busy_reserved_queue_total"
	before := billingInflightReservationMetricSnapshot()[queueBusyMetric]
	expired, err := svc.ReserveInflight(ctx, user, nil, nil, .1)
	require.Nil(t, expired)
	require.ErrorIs(t, err, ErrBillingAdmissionBusy, "queue wait is local backpressure, not a writer error")
	require.Equal(t, 1.0, billingInflightReservationMetricSnapshot()[queueBusyMetric]-before)
	close(unblock)
	require.NoError(t, awaitReservedBatch(t, ctx, result))
	next, err := svc.ReserveInflight(ctx, user, nil, nil, .1)
	require.NoError(t, err)
	next.HandlerDone()
	require.EqualValues(t, 2, processed.Load(), "timed-out queued items must not reach the writer")
}

func TestReservedBalanceBatchCanceledReadDoesNotTripSharedBreaker(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	request, abort := context.WithCancel(ctx)
	defer abort()
	started, unblock := make(chan struct{}), make(chan struct{})
	p := &reservedBalanceBatchStoreProbe{getBalance: func(dependency context.Context, userID int64) (float64, error) {
		if userID != 42 {
			return 10, nil
		}
		close(started)
		select {
		case <-unblock:
		case <-dependency.Done():
		}
		return 0, context.DeadlineExceeded
	}}
	svc := newReservedBatchProbe(t, p, 4)
	breaker := svc.circuitBreaker
	breaker.mu.Lock()
	breaker.failureThreshold = 1
	breaker.mu.Unlock()
	result := make(chan error, 1)
	go func() { result <- svc.CheckBillingEligibility(request, &User{ID: 42}, nil, nil, nil, "") }()
	awaitReservedBatch(t, ctx, started)
	abort()
	require.ErrorIs(t, awaitReservedBatch(t, ctx, result), context.Canceled)
	close(unblock)
	// A hold arrives on the same worker only after the breaker processes
	// the read result, so the next ordinary user exercises the final state.
	hold, err := svc.ReserveInflight(ctx, &User{ID: 42}, nil, nil, .1)
	require.NoError(t, err)
	hold.HandlerDone()
	require.NoError(t, svc.CheckBillingEligibility(ctx, &User{ID: 43}, nil, nil, nil, ""))
}

func TestReservedBalanceBatchMissingUserDoesNotTripSharedBreaker(t *testing.T) {
	p := &reservedBalanceBatchStoreProbe{getBalance: func(_ context.Context, userID int64) (float64, error) {
		if userID == 42 {
			return 0, ErrUserNotFound
		}
		return 10, nil
	}}
	svc := newReservedBatchProbe(t, p, 4)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for range 5 {
		require.ErrorIs(t, svc.CheckBillingEligibility(ctx, &User{ID: 42}, nil, nil, nil, ""), ErrInsufficientBalance)
	}
	require.NoError(t, svc.CheckBillingEligibility(ctx, &User{ID: 43}, nil, nil, nil, ""))
}

func TestReservedBalanceBatchRecoversPreWriteWalletContention(t *testing.T) {
	var batches [][]DurableBalanceBatchItem
	var dependencyDeadline time.Time
	p := &reservedBalanceBatchStoreProbe{write: func(ctx context.Context, items []DurableBalanceBatchItem) ([]DurableBalanceBatchDecision, error) {
		batches = append(batches, append([]DurableBalanceBatchItem(nil), items...))
		deadline, _ := ctx.Deadline()
		if len(batches) == 1 {
			dependencyDeadline = deadline
			return nil, ErrDurableBalanceWalletLockBusy
		}
		if !deadline.Equal(dependencyDeadline) {
			return nil, errors.New("retry extended the write deadline")
		}
		return allowReservedBatch(items), nil
	}}
	svc := newReservedBatchProbe(t, p, 4)
	before := billingInflightReservationMetricSnapshot()
	hold, err := svc.ReserveInflight(context.Background(), &User{ID: 42}, nil, nil, .1)
	require.NoError(t, err)
	require.True(t, hold.IsDurableBalance())
	defer hold.HandlerDone()
	require.Len(t, batches, 2)
	require.Equal(t, batches[0], batches[1], "retry the identical hold with the same accounting identity")
	after := billingInflightReservationMetricSnapshot()
	const refused = "modurelay_billing_inflight_reservation_busy_wallet_lock_total"
	require.Equal(t, before[refused], after[refused], "a saved request is not a lock refusal")
}

func TestReservedBalanceBatchDoesNotReplaySustainedContentionOrUnknownWrites(t *testing.T) {
	unknown := errors.New("commit acknowledgement lost")
	wrapped := fmt.Errorf("not a known pre-write result: %w", ErrDurableBalanceWalletLockBusy)
	for _, tc := range []struct {
		name       string
		first      error
		second     error
		want       error
		wantWrites int64
	}{
		{"sustained lock", ErrDurableBalanceWalletLockBusy, ErrDurableBalanceWalletLockBusy, ErrBillingAdmissionBusy, 6},
		{"unknown first write", unknown, nil, ErrBillingServiceUnavailable, 1},
		{"unknown retry write", ErrDurableBalanceWalletLockBusy, unknown, ErrBillingServiceUnavailable, 2},
		{"wrapped lock", wrapped, nil, ErrBillingAdmissionBusy, 1},
		{"settlement pressure", ErrDurableBalanceSettlementBacklog, nil, ErrBillingAdmissionBusy, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var writes, releases atomic.Int64
			p := &reservedBalanceBatchStoreProbe{
				write: func(_ context.Context, _ []DurableBalanceBatchItem) ([]DurableBalanceBatchDecision, error) {
					if writes.Add(1) == 1 {
						return nil, tc.first
					}
					return nil, tc.second
				},
				release: func(context.Context, []string) error { releases.Add(1); return nil },
			}
			svc := newReservedBatchProbe(t, p, 4)
			hold, err := svc.ReserveInflight(context.Background(), &User{ID: 42}, nil, nil, .1)
			require.Nil(t, hold)
			require.ErrorIs(t, err, tc.want)
			require.Equal(t, tc.wantWrites, writes.Load())
			svc.Stop()
			require.Zero(t, releases.Load(), "no confirmed hold can be released")
		})
	}
}

func TestReservedBalanceBatchSkipsCanceledItemsDuringWalletHandoff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		first := make(chan []DurableBalanceBatchItem, 1)
		second := make(chan []DurableBalanceBatchItem, 1)
		var writes atomic.Int64
		p := &reservedBalanceBatchStoreProbe{write: func(_ context.Context, items []DurableBalanceBatchItem) ([]DurableBalanceBatchDecision, error) {
			copyOfItems := append([]DurableBalanceBatchItem(nil), items...)
			if writes.Add(1) == 1 {
				first <- copyOfItems
				return nil, ErrDurableBalanceWalletLockBusy
			}
			second <- copyOfItems
			return allowReservedBatch(items), nil
		}}
		svc := newReservedBatchProbe(t, p, 4)
		defer svc.Stop()
		ctx := context.Background()
		canceled, cancel := context.WithCancel(ctx)
		defer cancel()
		reserve := func(ctx context.Context, amount float64) <-chan error {
			result := make(chan error, 1)
			go func() {
				hold, err := svc.ReserveInflight(ctx, &User{ID: 42}, nil, nil, amount)
				hold.HandlerDone()
				result <- err
			}()
			return result
		}
		a := reserve(canceled, .1)
		synctest.Wait()
		b := reserve(ctx, .2)
		synctest.Wait()
		initial := <-first
		synctest.Wait() // the first SQL attempt has returned; the handoff timer is pending
		require.Len(t, initial, 2)
		cancel()
		require.ErrorIs(t, <-a, context.Canceled)

		peer, err := svc.ReserveInflight(ctx, &User{ID: 43}, nil, nil, .1)
		require.NoError(t, err, "the hot lane cannot block a peer's SQL slot")
		peer.HandlerDone()
		require.Empty(t, second, "ordinary admission did not wait for the retry")
		require.NoError(t, <-b)
		require.Equal(t, initial[1:], <-second, "only the still-live hold is sent back to PostgreSQL")
		require.Zero(t, svc.reservedBalanceBatch.holdTickets.Load(), "canceled holds and completed retries both return their ticket")
	})
}

func TestReservedBalanceBatchRecoversLongerLockHandoffWithoutStallingReads(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Let the lock stay held through multiple 20 ms SQL attempts.
		// Healthy reads for this same user need no wallet lock.
		unlock := time.Now().Add(195 * time.Millisecond)
		firstMiss := make(chan struct{}, 1)
		p := &reservedBalanceBatchStoreProbe{write: func(_ context.Context, items []DurableBalanceBatchItem) ([]DurableBalanceBatchDecision, error) {
			if time.Now().Before(unlock) {
				time.Sleep(20 * time.Millisecond)
				if time.Now().Before(unlock) {
					select {
					case firstMiss <- struct{}{}:
					default:
					}
					return nil, ErrDurableBalanceWalletLockBusy
				}
			}
			return allowReservedBatch(items), nil
		}}
		svc := newReservedBatchProbe(t, p, 4)
		defer svc.Stop()
		ctx := context.Background()
		done := make(chan error, 1)
		go func() {
			hold, err := svc.ReserveInflight(ctx, &User{ID: 42}, nil, nil, .1)
			hold.HandlerDone()
			done <- err
		}()
		<-firstMiss
		synctest.Wait()
		require.NoError(t, svc.CheckBillingEligibility(ctx, &User{ID: 42}, nil, nil, nil, ""))
		require.True(t, time.Now().Before(unlock), "hot preflight can run during out-of-SQL backoff")
		require.NoError(t, <-done, "recover the same request after a longer pre-write wallet stall")
	})
}
