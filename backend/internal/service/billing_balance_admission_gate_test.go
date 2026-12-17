//go:build unit

package service

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestProtectedBalanceAdmissionRecoversAfterLocalSlotRelease(t *testing.T) {
	for _, phase := range []string{"eligibility", "hold"} {
		t.Run(phase, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				primary := &blockingProtectedBalanceStore{admissionBalanceRepoStub: admissionBalanceRepoStub{balance: 2}}
				cfg := &config.Config{}
				cfg.Database.MaxOpenConns = 4 // one SQL slot
				cfg.Billing.InflightReservation = config.InflightReservationConfig{Enabled: true, EnforceBalanceLimitOnFirstReservation: true}
				svc := NewBillingCacheService(nil, primary, nil, nil, nil, nil, cfg, nil)
				defer svc.Stop()
				ctx := context.Background()
				theOnlySlot, err := svc.acquireDurableBalanceAdmission(ctx, 42)
				require.NoError(t, err)
				defer func() {
					if theOnlySlot.gate != nil {
						theOnlySlot.release()
					}
				}()
				before := billingInflightReservationMetricSnapshot()
				done := make(chan error, 1)
				go func() {
					user := &User{ID: 43}
					if phase == "eligibility" {
						done <- svc.CheckBillingEligibility(ctx, user, nil, nil, nil, "")
						return
					}
					hold, err := svc.ReserveInflight(ctx, user, nil, nil, .1)
					hold.HandlerDone()
					done <- err
				}()
				synctest.Wait()
				require.Empty(t, done, "a distinct user must get a brief chance to acquire a slot")
				require.Zero(t, primary.reads.Load(), "waiting must not enter PostgreSQL")
				require.Same(t, ErrBillingAdmissionBusy, svc.CheckBillingEligibility(ctx, &User{ID: 42}, nil, nil, nil, ""))
				require.Same(t, ErrBillingAdmissionBusy, svc.CheckBillingEligibility(ctx, &User{ID: 43}, nil, nil, nil, ""), "a pending user cannot consume a second slot or queue position")
				// Recover a burst that outlasts the original 50 ms wait without
				// borrowing another SQL slot.
				time.Sleep(75 * time.Millisecond)
				require.Empty(t, done)
				theOnlySlot.release()
				theOnlySlot = durableBalanceAdmissionPermit{}
				require.NoError(t, <-done)
				after := billingInflightReservationMetricSnapshot()
				const capacity = "modurelay_billing_inflight_reservation_busy_local_capacity_total"
				require.Equal(t, before[capacity], after[capacity], "a recovered wait is not a rejection")
			})
		})
	}
}

func TestProtectedBalanceAdmissionBoundsLocalQueueAndReclaimsWaiters(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		primary := &blockingProtectedBalanceStore{admissionBalanceRepoStub: admissionBalanceRepoStub{balance: 2}}
		cfg := &config.Config{}
		cfg.Database.MaxOpenConns = 4
		cfg.Billing.InflightReservation = config.InflightReservationConfig{Enabled: true, EnforceBalanceLimitOnFirstReservation: true}
		svc := NewBillingCacheService(nil, primary, nil, nil, nil, nil, cfg, nil)
		defer svc.Stop()
		ctx := context.Background()
		slot, err := svc.acquireDurableBalanceAdmission(ctx, 42)
		require.NoError(t, err)
		defer slot.release()
		short, cancel := context.WithTimeout(ctx, 5*time.Millisecond)
		defer cancel()
		before := billingInflightReservationMetricSnapshot()
		var results [4]chan error
		for i := range results {
			results[i] = make(chan error, 1)
			caller := ctx
			if i == 0 {
				caller = short
			}
			go func() {
				results[i] <- svc.CheckBillingEligibility(caller, &User{ID: int64(43 + i)}, nil, nil, nil, "")
			}()
		}
		synctest.Wait()
		for _, result := range results {
			require.Empty(t, result)
		}
		start := time.Now()
		require.Same(t, ErrBillingAdmissionBusy, svc.CheckBillingEligibility(ctx, &User{ID: 47}, nil, nil, nil, ""), "a full queue cannot accept another waiter")
		require.Equal(t, start, time.Now(), "overflow returns immediately")
		err = <-results[0]
		require.ErrorIs(t, err, ErrBillingServiceUnavailable)
		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.Equal(t, 5*time.Millisecond, time.Since(start), "honor the shorter caller deadline")
		for _, result := range results[1:] {
			require.Same(t, ErrBillingAdmissionBusy, <-result, "sustained saturation is still a retryable 429")
		}
		require.Equal(t, 100*time.Millisecond, time.Since(start))
		require.Zero(t, primary.reads.Load())
		require.Zero(t, svc.durableBalanceAdmission.waiting.Load())
		const capacity = "modurelay_billing_inflight_reservation_busy_local_capacity_total"
		require.Equal(t, 4.0, billingInflightReservationMetricSnapshot()[capacity]-before[capacity], "count timeouts and overflow, not caller cancellation")

		// The deadline must remove both the queue ticket and the claim on
		// this user, so a following request can wait again.
		retry := make(chan error, 1)
		go func() {
			retry <- svc.CheckBillingEligibility(ctx, &User{ID: 43}, nil, nil, nil, "")
		}()
		synctest.Wait()
		require.Empty(t, retry)
		require.Same(t, ErrBillingAdmissionBusy, <-retry)
	})
}
