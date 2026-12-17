//go:build unit

package service

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

type blockingProtectedBalanceStore struct {
	admissionBalanceRepoStub
	started chan struct{}
	unblock chan struct{}
	failure error
}

func (r *blockingProtectedBalanceStore) ReserveDurableBalance(ctx context.Context, userID int64, _, _ string, _, _ decimal.Decimal, _ bool) (bool, error) {
	if userID == 42 && r.started != nil {
		close(r.started)
		select {
		case <-r.unblock:
		case <-ctx.Done():
			return false, ctx.Err()
		}
	}
	return r.failure == nil, r.failure
}

func (r *blockingProtectedBalanceStore) ReleaseDurableBalance(context.Context, int64, string) error {
	return nil
}

func TestProtectedBalanceAdmissionBoundsHotUserBeforeSQL(t *testing.T) {
	primary := &blockingProtectedBalanceStore{admissionBalanceRepoStub: admissionBalanceRepoStub{balance: 2}, started: make(chan struct{}), unblock: make(chan struct{})}
	cfg := &config.Config{}
	cfg.Database.MaxOpenConns = 16
	cfg.Billing.InflightReservation = config.InflightReservationConfig{Enabled: true, EnforceBalanceLimitOnFirstReservation: true}
	svc := NewBillingCacheService(nil, primary, nil, nil, nil, nil, cfg, nil)
	t.Cleanup(svc.Stop)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	finished := make(chan error, 1)
	go func() {
		hold, err := svc.ReserveInflight(ctx, &User{ID: 42}, nil, nil, 1)
		hold.HandlerDone()
		finished <- err
	}()
	select {
	case <-primary.started:
	case <-ctx.Done():
		t.Fatal("primary admission was not reached")
	}
	for i := 0; i < 20; i++ {
		err := svc.CheckBillingEligibility(ctx, &User{ID: 42}, nil, nil, nil, "")
		require.ErrorIs(t, err, ErrBillingAdmissionBusy)
	}
	require.Zero(t, primary.reads.Load(), "busy callers did not queue in the primary SQL pool")
	require.NoError(t, svc.CheckBillingEligibility(ctx, &User{ID: 43}, nil, nil, nil, ""))
	another, err := svc.ReserveInflight(ctx, &User{ID: 43}, nil, nil, 1)
	require.NoError(t, err)
	another.HandlerDone()
	close(primary.unblock)
	require.NoError(t, <-finished)
}

func TestProtectedBalanceAdmissionFailsClosedOnUnknownPrimaryCommit(t *testing.T) {
	primary := &blockingProtectedBalanceStore{failure: errors.New("transport lost before commit acknowledgement")}
	svc := newBalanceInvalidationRegressionService(t, newMemInflightCache(10), primary)
	svc.cfg.Billing.InflightReservation.EnforceBalanceLimitOnFirstReservation = true
	hold, err := svc.ReserveInflight(context.Background(), &User{ID: 42}, nil, nil, .1)
	require.Nil(t, hold)
	require.ErrorIs(t, err, ErrBillingServiceUnavailable)
	require.ErrorIs(t, err, primary.failure, "do not retry with a second hold or fall back")
}

func TestProtectedBalanceAdmissionCountsLocalRejectsByCause(t *testing.T) {
	primary := &blockingProtectedBalanceStore{admissionBalanceRepoStub: admissionBalanceRepoStub{balance: 2}}
	cfg := &config.Config{}
	cfg.Database.MaxOpenConns = 4 // one local primary admission slot
	cfg.Billing.InflightReservation = config.InflightReservationConfig{Enabled: true, EnforceBalanceLimitOnFirstReservation: true}
	svc := NewBillingCacheService(nil, primary, nil, nil, nil, nil, cfg, nil)
	t.Cleanup(svc.Stop)
	before := billingInflightReservationMetricSnapshot()
	letGo, err := svc.acquireDurableBalanceAdmission(context.Background(), 42)
	require.NoError(t, err)
	defer letGo.release()

	ctx := context.Background()
	err = svc.CheckBillingEligibility(ctx, &User{ID: 42}, nil, nil, nil, "")
	require.Same(t, ErrBillingAdmissionBusy, err, "same-user refusal retains the public error")
	hold, err := svc.ReserveInflight(ctx, &User{ID: 43}, nil, nil, .1)
	require.Nil(t, hold)
	require.Same(t, ErrBillingAdmissionBusy, err, "instance-wide refusal retains the public error")
	require.Zero(t, primary.reads.Load())
	after := billingInflightReservationMetricSnapshot()
	for name, wanted := range map[string]float64{"local_user": 1, "local_capacity": 1, "wallet_lock": 0, "settlement_backlog": 0} {
		metric := "modurelay_billing_inflight_reservation_busy_" + name + "_total"
		require.Contains(t, after, metric)
		require.Equal(t, wanted, after[metric]-before[metric], metric)
	}
	const total = "modurelay_billing_inflight_reservation_busy_total"
	require.Equal(t, 2.0, after[total]-before[total], "one count per rejected request")
}

func TestProtectedBalanceAdmissionGateKeepsBoundsAcrossConcurrentTenants(t *testing.T) {
	const limit, callers = 4, 96
	svc := &BillingCacheService{durableBalanceAdmission: newDurableBalanceAdmissionGate(limit * 4)}
	// Hold the winners until all attempts have returned. Multiple users map
	// to the same shard, and retrying a winning ID must still be rejected.
	for wave := range 2 {
		type acquisition struct {
			permit durableBalanceAdmissionPermit
			userID int64
			err    error
		}
		goNow := make(chan struct{})
		results := make(chan acquisition, callers)
		for i := range callers {
			id := int64(wave*callers+i%16+1) * 32
			go func() {
				<-goNow
				permit, err := svc.acquireDurableBalanceAdmission(context.Background(), id)
				results <- acquisition{permit, id, err}
			}()
		}
		close(goNow)
		winners := make(map[int64]durableBalanceAdmissionPermit)
		for range callers {
			a := <-results
			if a.err != nil {
				require.Same(t, ErrBillingAdmissionBusy, a.err)
				continue
			}
			require.NotContains(t, winners, a.userID)
			winners[a.userID] = a.permit
		}
		require.Len(t, winners, limit)
		for _, permit := range winners {
			permit.release()
		}
		require.Empty(t, svc.durableBalanceAdmission.slots)
		require.Zero(t, svc.durableBalanceAdmission.waiting.Load())
	}
}

func TestProtectedBalanceAdmissionCountsStoreRejectsByCause(t *testing.T) {
	for _, tc := range []struct {
		cause  error
		metric string
	}{
		{ErrDurableBalanceWalletLockBusy, "wallet_lock"},
		{ErrDurableBalanceSettlementBacklog, "settlement_backlog"},
		{errDurableBalanceReservedQueue, "reserved_queue"},
		{ErrBillingAdmissionBusy, "unclassified"},
	} {
		t.Run(tc.metric, func(t *testing.T) {
			primary := &blockingProtectedBalanceStore{failure: fmt.Errorf("storage adapter: %w", tc.cause)}
			cfg := &config.Config{}
			cfg.Database.MaxOpenConns = 4
			cfg.Billing.InflightReservation = config.InflightReservationConfig{Enabled: true, EnforceBalanceLimitOnFirstReservation: true}
			svc := NewBillingCacheService(nil, primary, nil, nil, nil, nil, cfg, nil)
			t.Cleanup(svc.Stop)
			before := billingInflightReservationMetricSnapshot()
			hold, err := svc.ReserveInflight(context.Background(), &User{ID: 42}, nil, nil, .1)
			require.Nil(t, hold)
			require.Same(t, ErrBillingAdmissionBusy, err)
			after := billingInflightReservationMetricSnapshot()
			for _, reason := range []string{"local_user", "local_capacity", "wallet_lock", "settlement_backlog", "reserved_queue", "unclassified"} {
				metric := "modurelay_billing_inflight_reservation_busy_" + reason + "_total"
				want := 0.0
				if reason == tc.metric {
					want = 1
				}
				require.Equal(t, want, after[metric]-before[metric], metric)
			}
		})
	}
}

type walletRetryProbe struct {
	blockingProtectedBalanceStore
	calls         int
	firstID       string
	firstDeadline time.Time
	reply         func(int) error
}

func (p *walletRetryProbe) ReserveDurableBalance(ctx context.Context, _ int64, id, _ string, _, _ decimal.Decimal, _ bool) (bool, error) {
	p.calls++
	deadline, _ := ctx.Deadline()
	if p.calls == 1 {
		p.firstID, p.firstDeadline = id, deadline
	} else if id != p.firstID || deadline != p.firstDeadline {
		return false, errors.New("retry changed hold identity or deadline")
	}
	err := p.reply(p.calls)
	return err == nil, err
}

func TestProtectedBalanceAdmissionRetriesOnlyProvenPreWriteWalletContention(t *testing.T) {
	unknown := ErrBillingServiceUnavailable.WithCause(errors.New("lost commit confirmation"))
	for _, tc := range []struct {
		name                                                        string
		first, second, wantErr                                      error
		wantAttempts                                                int
		reserveUser, defaultProfile, noJournal, resize, cancelFirst bool
	}{
		{name: "short contention cleared", first: ErrDurableBalanceWalletLockBusy, wantAttempts: 2},
		{name: "persistent contention", first: ErrDurableBalanceWalletLockBusy, second: ErrDurableBalanceWalletLockBusy, wantErr: ErrBillingAdmissionBusy, wantAttempts: 2},
		{name: "uncertain second commit", first: ErrDurableBalanceWalletLockBusy, second: unknown, wantErr: ErrBillingServiceUnavailable, wantAttempts: 2},
		{name: "classified backlog is not a lock", first: ErrDurableBalanceSettlementBacklog, wantErr: ErrBillingAdmissionBusy, wantAttempts: 1},
		{name: "bare busy is not known to be pre-write", first: ErrBillingAdmissionBusy, wantErr: ErrBillingAdmissionBusy, wantAttempts: 1},
		{name: "uncertain first commit", first: unknown, wantErr: ErrBillingServiceUnavailable, wantAttempts: 1},
		{name: "default profile", first: ErrDurableBalanceWalletLockBusy, wantErr: ErrBillingAdmissionBusy, wantAttempts: 1, defaultProfile: true},
		{name: "non-journal", first: ErrDurableBalanceWalletLockBusy, wantErr: ErrBillingAdmissionBusy, wantAttempts: 1, noJournal: true},
		{name: "reserved cohort", first: ErrDurableBalanceWalletLockBusy, wantErr: ErrBillingAdmissionBusy, wantAttempts: 1, reserveUser: true},
		{name: "resize", first: ErrDurableBalanceWalletLockBusy, wantErr: ErrBillingAdmissionBusy, wantAttempts: 1, resize: true},
		{name: "caller canceled after miss", first: ErrDurableBalanceWalletLockBusy, wantErr: context.Canceled, wantAttempts: 1, cancelFirst: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			primary := &walletRetryProbe{reply: func(call int) error {
				if call == 1 {
					if tc.cancelFirst {
						cancel()
					}
					return tc.first
				}
				return tc.second
			}}
			cfg := &config.Config{}
			if !tc.defaultProfile {
				cfg.Deployment.Profile = config.DeploymentProfileCluster
			}
			cfg.Database.MaxOpenConns = 16
			cfg.Gateway.Admission = config.GatewayAdmissionConfig{Enabled: true, ReservedUserID: 42, InstanceReservedLimit: 1}
			cfg.Billing.InflightReservation = config.InflightReservationConfig{Enabled: true, EnforceBalanceLimitOnFirstReservation: true}
			cfg.Billing.DurableUsageSettlement = config.DurableUsageSettlementConfig{Enabled: !tc.noJournal, MaxInFlight: 8, MaxInFlightPerUser: 2, MaxPendingAgeSeconds: 5}
			svc := NewBillingCacheService(nil, primary, nil, nil, nil, nil, cfg, nil)
			t.Cleanup(svc.Stop)
			svc.durableUsage = newDurableUsageRuntime(nil, cfg, svc, nil, nil, nil)
			svc.durableUsage.health.Store(&durableUsageHealth{checkedAt: time.Now()})
			id := int64(43)
			if tc.reserveUser {
				id = 42
			}
			ctx, done, err := svc.AdmitDurableUsage(ctx, &APIKey{ID: id, User: &User{ID: id}})
			require.NoError(t, err)
			defer done()
			var old *InflightReservation
			if tc.resize {
				old = &InflightReservation{requestID: "resize-fixture", userID: id}
			}
			hold, err := svc.reserveDurableBalance(ctx, id, .1, old)
			if tc.wantErr == nil {
				require.NoError(t, err)
				require.NotNil(t, hold)
				hold.HandlerDone()
			} else {
				require.ErrorIs(t, err, tc.wantErr)
				require.Nil(t, hold)
			}
			require.Equal(t, tc.wantAttempts, primary.calls)
		})
	}
}

// Measure the in-process guard only. This is not a SQL or SSE throughput test.
func BenchmarkDurableBalanceAdmissionGate(b *testing.B) {
	for _, mode := range []struct {
		name     string
		limit    int
		saturate bool
	}{
		{name: "admitted_steady", limit: 32},
		{name: "rejected_at_capacity", limit: 1, saturate: true},
	} {
		b.Run(mode.name, func(b *testing.B) {
			cfg := &config.Config{}
			cfg.Database.MaxOpenConns = mode.limit * 4
			svc := NewBillingCacheService(nil, nil, nil, nil, nil, nil, cfg, nil)
			defer svc.Stop()
			if mode.saturate {
				letGo, err := svc.acquireDurableBalanceAdmission(context.Background(), 1)
				if err != nil {
					b.Fatal(err)
				}
				defer letGo.release()
				// Benchmark immediate rejection with the wait budget already full.
				svc.durableBalanceAdmission.waiting.Store(int64(mode.limit * durableBalanceAdmissionWaitersRatio))
			}
			var worker atomic.Int64
			var unexpected atomic.Bool
			b.ReportAllocs()
			b.ResetTimer()
			b.RunParallel(func(p *testing.PB) {
				id := worker.Add(1) << 32
				for p.Next() {
					id++
					letGo, err := svc.acquireDurableBalanceAdmission(context.Background(), id)
					if err == nil {
						letGo.release()
					}
					if (err != nil) != mode.saturate {
						unexpected.Store(true)
					}
				}
			})
			b.StopTimer()
			if unexpected.Load() {
				b.Fatal("benchmark did not run in the requested admission mode")
			}
		})
	}
}
