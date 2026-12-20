package service

import (
	"context"
	"errors"
	"math"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestAdaptiveBalanceBatchCoalescesWithoutAnAssignedUserAndKeepsColdUserMoving(t *testing.T) {
	for _, uncertain := range []bool{false, true} {
		name := "confirmed"
		if uncertain {
			name = "unknown commit"
		}
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx := context.Background()
				const hot = 601
				started, proceed := make(chan struct{}), make(chan struct{})
				loss := errors.New("test lost the commit acknowledgement")
				p := &blockedAdaptiveHoldProbe{userID: hot, started: started, proceed: proceed, reservedBalanceBatchStoreProbe: reservedBalanceBatchStoreProbe{
					write: func(_ context.Context, items []DurableBalanceBatchItem) ([]DurableBalanceBatchDecision, error) {
						if uncertain {
							return nil, loss
						}
						return allowReservedBatch(items), nil
					},
					release: func(_ context.Context, ids []string) error {
						t.Errorf("cannot release unconfirmed hold IDs: %v", ids)
						return nil
					},
				}}
				cfg := &config.Config{Deployment: config.DeploymentConfig{Profile: config.DeploymentProfileCluster}}
				cfg.Database.MaxOpenConns = 16
				cfg.Billing.InflightReservation = config.InflightReservationConfig{Enabled: true, EnforceBalanceLimitOnFirstReservation: true, AdaptiveBatchEnabled: true}
				svc := NewBillingCacheService(nil, p, nil, nil, nil, nil, cfg, nil)
				defer svc.Stop()
				unblock := sync.OnceFunc(func() { close(proceed) })
				defer unblock()
				first := make(chan error, 1)
				go func() {
					hold, err := svc.ReserveInflight(ctx, &User{ID: hot}, nil, nil, 1)
					if hold != nil {
						hold.HandlerDone()
					}
					first <- err
				}()
				<-started
				type result struct {
					hold *InflightReservation
					err  error
				}
				results := make(chan result, 4)
				for range 4 {
					go func() { h, err := svc.ReserveInflight(ctx, &User{ID: hot}, nil, nil, 1); results <- result{h, err} }()
				}
				synctest.Wait()
				cold, err := svc.ReserveInflight(ctx, &User{ID: 602}, nil, nil, 1)
				unblock()
				require.NoError(t, err, "a blocked tenant does not occupy all database workers")
				cold.HandlerDone()
				require.NoError(t, <-first)
				ids := map[string]bool{}
				for range 4 {
					got := <-results
					if uncertain {
						require.ErrorIs(t, got.err, ErrBillingServiceUnavailable)
						require.Nil(t, got.hold)
					} else {
						require.NoError(t, got.err)
						require.False(t, ids[got.hold.requestID])
						ids[got.hold.requestID] = true
						got.hold.HandlerDone()
					}
				}
				require.EqualValues(t, 2, p.regularHolds.Load(), "both singletons use the existing writer, not the batch writer")
				require.EqualValues(t, 1, p.batchWrites.Load(), "the hot cohort shares one known outcome; an unknown result is never replayed")
			})
		})
	}
}

type adaptiveSlotProbe struct {
	reservedUserSlotProbe
	blockUser        int64
	started, proceed chan struct{}
}

func (p *adaptiveSlotProbe) AcquireUserSlot(ctx context.Context, user int64, limit int, id string) (bool, error) {
	if user == p.blockUser {
		close(p.started)
		<-p.proceed
	}
	return p.reservedUserSlotProbe.AcquireUserSlot(ctx, user, limit, id)
}

func TestAdaptiveUserSlotBatchPreservesEachLimitAndDoesNotMixUsers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const hot = 901
		cache := &adaptiveSlotProbe{blockUser: hot, started: make(chan struct{}), proceed: make(chan struct{})}
		called := make(chan []UserSlotBatchRequest, 1)
		cache.acquire = func(_ context.Context, user int64, items []UserSlotBatchRequest) ([]bool, error) {
			require.EqualValues(t, hot, user)
			called <- append([]UserSlotBatchRequest(nil), items...)
			result := make([]bool, len(items))
			for i, item := range items {
				result[i] = item.Limit == 20
			}
			return result, nil
		}
		cfg := &config.Config{}
		cfg.Gateway.Admission.AdaptiveUserSlotBatchEnabled = true
		cfg.Redis.PoolSize = 32
		s, err := ProvideConcurrencyService(cache, nil, cfg)
		require.NoError(t, err)
		defer s.Stop()
		ctx := context.Background()
		type result struct {
			slot *AcquireResult
			err  error
		}
		results := make(chan result, 4)
		acquire := func(limit int) { slot, err := s.AcquireUserSlot(ctx, hot, limit); results <- result{slot, err} }
		go acquire(20)
		<-cache.started
		go acquire(20)
		go acquire(1)
		go acquire(1)
		synctest.Wait()
		cold, err := s.AcquireUserSlot(ctx, hot+1, 1)
		close(cache.proceed)
		require.NoError(t, err)
		require.True(t, cold.Acquired)
		cold.ReleaseFunc()
		batch := <-called
		require.Len(t, batch, 3)
		identities := make(map[string]int)
		for _, item := range batch {
			identities[item.RequestID] = item.Limit
		}
		require.Len(t, identities, 3)
		var count int
		for range 4 {
			got := <-results
			require.NoError(t, got.err)
			if got.slot.Acquired {
				count++
				got.slot.ReleaseFunc()
			}
		}
		require.Equal(t, 2, count)
		require.EqualValues(t, 2, cache.direct.Load())
	})
}

type adaptiveWalletHandoffFixture struct {
	reservedBalanceBatchStoreProbe
	fastErr       error
	retryErr      error
	fastID        string
	deadline      time.Time
	calls         atomic.Int32
	retries       atomic.Int32
	invalidReplay atomic.Bool
}

func (p *adaptiveWalletHandoffFixture) ReserveDurableBalance(ctx context.Context, _ int64, id, _ string, _, _ decimal.Decimal, _ bool) (bool, error) {
	deadline, _ := ctx.Deadline()
	n := p.calls.Add(1)
	if n == 1 {
		p.fastID = id
		p.deadline = deadline
	}
	if id != p.fastID || deadline != p.deadline {
		p.invalidReplay.Store(true)
		return false, errors.New("changed wallet hold identity or deadline on lock handoff")
	}
	return p.fastErr == nil, p.fastErr
}

func (p *adaptiveWalletHandoffFixture) ReserveDurableBalanceBatch(ctx context.Context, _ int64, _ decimal.Decimal, items []DurableBalanceBatchItem) ([]DurableBalanceBatchDecision, error) {
	deadline, _ := ctx.Deadline()
	if len(items) != 1 || items[0].ReservationID != p.fastID || deadline != p.deadline || !items[0].Amount.Equal(decimal.RequireFromString("0.1")) {
		p.invalidReplay.Store(true)
		return nil, errors.New("changed wallet hold identity, amount or deadline on lock retry")
	}
	n := p.retries.Add(1)
	if p.retryErr != nil {
		return nil, p.retryErr
	}
	if n == 1 {
		return nil, ErrDurableBalanceWalletLockBusy
	}
	return allowReservedBatch(items), nil
}

func TestAdaptiveBalanceHandoffWaitsOnlyAfterAProvenLockMiss(t *testing.T) {
	lostReply := errors.New("lost reserve commit acknowledgement")
	for _, tc := range []struct {
		name               string
		firstErr, retryErr error
		wantRetries        int32
		wantGrant          bool
	}{
		{name: "idle_single_uses_fast_writer", wantGrant: true},
		{name: "known_prewrite_miss_uses_bounded_writer", firstErr: ErrDurableBalanceWalletLockBusy, wantRetries: 2, wantGrant: true},
		{name: "unknown_first_commit_is_not_retried", firstErr: lostReply},
		{name: "unknown_retry_is_not_retried_again", firstErr: ErrDurableBalanceWalletLockBusy, retryErr: lostReply, wantRetries: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &adaptiveWalletHandoffFixture{fastErr: tc.firstErr, retryErr: tc.retryErr}
			cfg := &config.Config{Deployment: config.DeploymentConfig{Profile: config.DeploymentProfileCluster}}
			cfg.Database.MaxOpenConns = 16
			cfg.Billing.InflightReservation = config.InflightReservationConfig{Enabled: true, EnforceBalanceLimitOnFirstReservation: true, AdaptiveBatchEnabled: true}
			s := NewBillingCacheService(nil, p, nil, nil, nil, nil, cfg, nil)
			t.Cleanup(s.Stop)
			hold, err := s.ReserveInflight(t.Context(), &User{ID: 42}, nil, nil, .1)
			require.EqualValues(t, 1, p.calls.Load(), "only the first singleton uses the immediate try-lock")
			require.Equal(t, tc.wantRetries, p.retries.Load())
			require.False(t, p.invalidReplay.Load())
			if tc.wantGrant {
				require.NoError(t, err)
				require.NotNil(t, hold)
				hold.HandlerDone()
			} else {
				require.ErrorIs(t, err, ErrBillingServiceUnavailable)
				require.Nil(t, hold)
			}
		})
	}
}

// This optional primary reader keeps the old single-wallet interface too.
type adaptivePrimaryBalancesProbe struct {
	reservedBalanceBatchStoreProbe
	readMany func(context.Context, []int64) (map[int64]float64, error)
}

func (p *adaptivePrimaryBalancesProbe) GetBalancesForAdmission(ctx context.Context, ids []int64) (map[int64]float64, error) {
	return p.readMany(ctx, ids)
}

func TestAdaptiveBalanceEligibilityBatchesIndependentWallets(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		started, proceed := make(chan struct{}), make(chan struct{})
		var bulk [][]int64
		probe := &adaptivePrimaryBalancesProbe{
			reservedBalanceBatchStoreProbe: reservedBalanceBatchStoreProbe{getBalance: func(_ context.Context, id int64) (float64, error) {
				if id == 601 {
					close(started)
					<-proceed
				}
				return 10, nil
			}},
			readMany: func(_ context.Context, ids []int64) (map[int64]float64, error) {
				bulk = append(bulk, append([]int64(nil), ids...))
				return map[int64]float64{602: 10, 604: 0, 605: math.NaN()}, nil
			},
		}
		cfg := &config.Config{Deployment: config.DeploymentConfig{Profile: config.DeploymentProfileCluster}}
		cfg.Database.MaxOpenConns = 4 // one SQL worker; build a deterministic queue behind a singleton
		cfg.Billing.InflightReservation = config.InflightReservationConfig{Enabled: true, EnforceBalanceLimitOnFirstReservation: true, AdaptiveBatchEnabled: true}
		cfg.Billing.CircuitBreaker = config.CircuitBreakerConfig{Enabled: true, FailureThreshold: 1}
		svc := NewBillingCacheService(nil, probe, nil, nil, nil, nil, cfg, nil)
		defer svc.Stop()
		single := make(chan error, 1)
		go func() { single <- svc.checkBalanceEligibility(ctx, 601) }()
		<-started // no timer delay to coalesce future work

		ids := []int64{602, 602, 603, 604, 605}
		results := make([]chan error, len(ids))
		for i, id := range ids {
			results[i] = make(chan error, 1)
			go func() { results[i] <- svc.checkBalanceEligibility(ctx, id) }()
			synctest.Wait()
		}
		close(proceed)
		require.NoError(t, <-single)
		errs := make([]error, len(ids))
		for i, ch := range results {
			errs[i] = <-ch
		}
		synctest.Wait()
		require.Equal(t, [][]int64{{602, 603, 604, 605}}, bulk, "independent ready wallets share a primary query with one lookup per wallet")
		require.EqualValues(t, 1, probe.regularReads.Load(), "only the uncongested wallet uses a single read")
		require.NoError(t, errs[0])
		require.NoError(t, errs[1])
		require.ErrorIs(t, errs[2], ErrInsufficientBalance)
		require.ErrorIs(t, errs[3], ErrInsufficientBalance)
		require.ErrorIs(t, errs[4], ErrBillingServiceUnavailable)
		require.NoError(t, svc.checkBalanceEligibility(ctx, 606), "bad tenant data must not open the dependency circuit")
	})
}

func TestAdaptiveBalanceEligibilityGroupDependencyFailureIsNotAResult(t *testing.T) {
	for _, cancelCallers := range []bool{false, true} {
		name := "live callers"
		if cancelCallers {
			name = "abandoned callers"
		}
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancelCall := context.WithCancel(t.Context())
				defer cancelCall()
				blocked, unblock := make(chan struct{}), make(chan struct{})
				reading, finish := make(chan []int64, 1), make(chan struct{})
				failure := errors.New("primary fixture lost reply")
				probe := &adaptivePrimaryBalancesProbe{
					reservedBalanceBatchStoreProbe: reservedBalanceBatchStoreProbe{getBalance: func(_ context.Context, _ int64) (float64, error) {
						close(blocked)
						<-unblock
						return 10, nil
					}},
					readMany: func(_ context.Context, ids []int64) (map[int64]float64, error) {
						reading <- append([]int64(nil), ids...)
						<-finish
						return map[int64]float64{602: 10}, failure
					},
				}
				cfg := &config.Config{Deployment: config.DeploymentConfig{Profile: config.DeploymentProfileCluster}}
				cfg.Database.MaxOpenConns = 4
				cfg.Billing.InflightReservation = config.InflightReservationConfig{Enabled: true, EnforceBalanceLimitOnFirstReservation: true, AdaptiveBatchEnabled: true}
				cfg.Billing.CircuitBreaker = config.CircuitBreakerConfig{Enabled: true, FailureThreshold: 2}
				svc := NewBillingCacheService(nil, probe, nil, nil, nil, nil, cfg, nil)
				defer svc.Stop()
				starter, results := make(chan error, 1), make(chan error, 2)
				go func() { starter <- svc.checkBalanceEligibility(ctx, 601) }()
				<-blocked
				for _, user := range []int64{602, 603} {
					go func() { results <- svc.checkBalanceEligibility(ctx, user) }()
				}
				synctest.Wait()
				close(unblock)
				queried := <-reading
				if cancelCallers {
					cancelCall()
					synctest.Wait()
				}
				close(finish)
				require.ElementsMatch(t, []int64{602, 603}, queried)
				require.NoError(t, <-starter)
				for range 2 {
					err := <-results
					require.ErrorIs(t, err, ErrBillingServiceUnavailable)
				}
				synctest.Wait()
				want := 1
				if cancelCallers {
					want = 0
				}
				svc.circuitBreaker.mu.Lock()
				actual := svc.circuitBreaker.failures
				svc.circuitBreaker.mu.Unlock()
				require.Equal(t, want, actual, "count live dependency operations, not canceled work or number of wallets")
				require.EqualValues(t, 1, probe.regularReads.Load(), "never retry an error or authorize from partial results")
			})
		})
	}
}

func TestAdaptiveHotWalletGatherBatchesLateWritesAndYieldsToPeers(t *testing.T) {
	for _, interrupt := range []bool{false, true} {
		name := "late writes"
		if interrupt {
			name = "ready peer"
		}
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				const hot int64 = 601
				started, proceed := make(chan struct{}), make(chan struct{})
				batches := make(chan []DurableBalanceBatchItem, 10)
				store := &blockedAdaptiveHoldProbe{userID: hot, started: started, proceed: proceed, reservedBalanceBatchStoreProbe: reservedBalanceBatchStoreProbe{
					write: func(_ context.Context, items []DurableBalanceBatchItem) ([]DurableBalanceBatchDecision, error) {
						batches <- append([]DurableBalanceBatchItem(nil), items...)
						return allowReservedBatch(items), nil
					},
				}}
				cfg := &config.Config{Deployment: config.DeploymentConfig{Profile: config.DeploymentProfileCluster}}
				cfg.Database.MaxOpenConns = 16
				cfg.Billing.InflightReservation = config.InflightReservationConfig{Enabled: true, EnforceBalanceLimitOnFirstReservation: true, AdaptiveBatchEnabled: true}
				svc := NewBillingCacheService(nil, store, nil, nil, nil, nil, cfg, nil)
				defer svc.Stop()
				unblock := sync.OnceFunc(func() { close(proceed) })
				defer unblock()
				ctx := t.Context()
				first := make(chan error, 1)
				go func() {
					hold, err := svc.ReserveInflight(ctx, &User{ID: hot}, nil, nil, .15)
					if hold != nil {
						hold.HandlerDone()
					}
					first <- err
				}()
				<-started
				type result struct {
					id  string
					err error
				}
				receipts := make(chan result, 12)
				reserve := func(ctx context.Context) {
					h, err := svc.ReserveInflight(ctx, &User{ID: hot}, nil, nil, .15)
					out := result{err: err}
					if h != nil {
						out.id = h.requestID
						h.HandlerDone()
					}
					receipts <- out
				}
				for range 6 {
					go reserve(ctx)
				}
				synctest.Wait()
				unblock()
				require.NoError(t, <-first)
				synctest.Wait()
				require.Empty(t, batches, "a hot ready batch provides a short window for already arriving writes")
				want := 6
				if interrupt {
					stamp := time.Now()
					hold, err := svc.ReserveInflight(ctx, &User{ID: 602}, nil, nil, .15)
					require.NoError(t, err)
					hold.HandlerDone()
					synctest.Wait()
					require.NotEmpty(t, batches, "a ready peer ends the gather immediately")
					require.Equal(t, stamp, time.Now(), "cold admission does not wait out a hot gather timer")
				} else {
					for range 2 {
						go reserve(ctx)
					}
					canceled, cancel := context.WithCancel(ctx)
					go reserve(canceled)
					synctest.Wait()
					cancel()
					time.Sleep(8 * time.Millisecond)
					want += 2
				}
				items := <-batches
				require.Len(t, items, want, "use exactly one durable write for the hot cohort's live requests")
				seen := map[string]bool{}
				for _, item := range items {
					require.False(t, seen[item.ReservationID])
					seen[item.ReservationID] = true
				}
				wantCanceled := 0
				if !interrupt {
					wantCanceled = 1
				}
				var canceled int
				for range want + wantCanceled {
					r := <-receipts
					if r.err != nil {
						require.ErrorIs(t, r.err, context.Canceled)
						require.Empty(t, r.id)
						canceled++
						continue
					}
					require.True(t, seen[r.id], "return only a reservation persisted in that batch")
					delete(seen, r.id)
				}
				require.Equal(t, wantCanceled, canceled)
				require.Empty(t, seen)
				require.Empty(t, batches)
			})
		})
	}
}

func TestAdaptiveHotWalletAbsorbsBurstInOneBoundedTurn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const hot, cold, n = 601, 602, 100
		started, resume := make(chan struct{}), make(chan struct{})
		batches := make(chan int, n)
		store := &blockedAdaptiveHoldProbe{userID: hot, started: started, proceed: resume, reservedBalanceBatchStoreProbe: reservedBalanceBatchStoreProbe{
			write: func(_ context.Context, items []DurableBalanceBatchItem) ([]DurableBalanceBatchDecision, error) {
				batches <- len(items)
				return allowReservedBatch(items), nil
			},
		}}
		cfg := &config.Config{Deployment: config.DeploymentConfig{Profile: config.DeploymentProfileCluster}}
		cfg.Database.MaxOpenConns = 16
		cfg.Billing.InflightReservation = config.InflightReservationConfig{Enabled: true, EnforceBalanceLimitOnFirstReservation: true, AdaptiveBatchEnabled: true}
		svc := NewBillingCacheService(nil, store, nil, nil, nil, nil, cfg, nil)
		defer svc.Stop()
		unblock := sync.OnceFunc(func() { close(resume) })
		defer unblock()
		ctx := t.Context()
		first := make(chan error, 1)
		go func() {
			hold, err := svc.ReserveInflight(ctx, &User{ID: hot}, nil, nil, .1)
			if hold != nil {
				hold.HandlerDone()
			}
			first <- err
		}()
		<-started
		results := make(chan error, n)
		for range n {
			go func() {
				hold, err := svc.ReserveInflight(ctx, &User{ID: hot}, nil, nil, .1)
				if hold != nil {
					hold.HandlerDone()
				}
				results <- err
			}()
		}
		synctest.Wait()
		start := time.Now()
		err := svc.checkBalanceEligibility(ctx, cold)
		unblock()
		require.NoError(t, err)
		require.Equal(t, start, time.Now(), "a filled hot wallet queue must leave a worker for a peer")
		require.NoError(t, <-first)
		for range n {
			require.NoError(t, <-results)
		}
		require.Len(t, batches, 1)
		require.Equal(t, n, <-batches)
	})
}
