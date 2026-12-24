package handler

import (
	"context"
	"errors"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

type handlerDispatchSlotCache struct{ helperConcurrencyCacheStub }

func (*handlerDispatchSlotCache) AcquireUserSlots(_ context.Context, _ int64, requests []service.UserSlotBatchRequest) ([]bool, error) {
	allowed := make([]bool, len(requests))
	for i := range allowed {
		allowed[i] = true
	}
	return allowed, nil
}

func (s *handlerDispatchSlotCache) ReleaseUserSlots(ctx context.Context, userID int64, ids []string) error {
	for _, id := range ids {
		if err := s.ReleaseUserSlot(ctx, userID, id); err != nil {
			return err
		}
	}
	return nil
}

type handlerDispatchBalanceStore struct {
	service.UserRepository
	balance    float64
	reserveErr error
}

func (s *handlerDispatchBalanceStore) GetBalance(context.Context, int64) (float64, error) {
	return s.balance, nil
}

func (s *handlerDispatchBalanceStore) ReserveDurableBalance(context.Context, int64, string, string, decimal.Decimal, decimal.Decimal, bool) (bool, error) {
	return false, s.reserveErr
}

func (*handlerDispatchBalanceStore) ReleaseDurableBalance(context.Context, int64, string) error {
	return errors.New("fixture never creates a confirmed hold")
}

func (*handlerDispatchBalanceStore) ReserveDurableBalanceBatch(context.Context, int64, decimal.Decimal, []service.DurableBalanceBatchItem) ([]service.DurableBalanceBatchDecision, error) {
	return nil, errors.New("fixture only exercises the single item writer")
}

func (*handlerDispatchBalanceStore) ReleaseDurableBalanceBatch(context.Context, int64, []string) error {
	return errors.New("fixture never creates a confirmed hold")
}

func TestTextAdmissionReturnsDispatchCreditOnEarlyExit(t *testing.T) {
	for _, mode := range []string{"preflight", "skip-estimate", "unpriced", "insufficient", "unknown"} {
		t.Run(mode, func(t *testing.T) {
			cfg := &config.Config{}
			cfg.Database.MaxOpenConns = 24
			cfg.Redis.PoolSize = 64
			cfg.Gateway.Admission.AdaptiveUserSlotBatchEnabled = true
			cfg.Billing.InflightReservation = config.InflightReservationConfig{
				Enabled: true, AdaptiveBatchEnabled: true, EnforceBalanceLimitOnFirstReservation: true,
				FailClosedOnUnpriced: mode == "unpriced",
			}
			store := &handlerDispatchBalanceStore{balance: 5}
			if mode == "preflight" {
				store.balance = 0
			}
			if mode == "unknown" {
				store.reserveErr = errors.New("fixture lost hold acknowledgement")
			}
			billing := service.NewBillingCacheService(nil, store, nil, nil, nil, nil, cfg, nil)
			t.Cleanup(billing.Stop)
			cache := &handlerDispatchSlotCache{helperConcurrencyCacheStub{userSeq: []bool{true, true}}}
			concurrency, err := service.ProvideConcurrencyService(cache, nil, cfg)
			require.NoError(t, err)
			t.Cleanup(concurrency.Stop)
			c := newInflightTestGinContext()
			c.Request.URL.Path = EndpointResponses
			key := &service.APIKey{User: &service.User{ID: 42, Concurrency: 500}}
			done, ok := admitDurableUsageRequest(c, billing, key, func(_ *gin.Context, status int, code, message string) {
				t.Fatalf("unexpected admission error: %d %s: %s", status, code, message)
			})
			require.True(t, ok)
			defer done()
			first, err := concurrency.AcquireUserSlot(c.Request.Context(), key.User.ID, key.User.Concurrency)
			require.NoError(t, err)
			require.True(t, first.Acquired)
			release := wrapReleaseOnDone(c.Request.Context(), first.ReleaseFunc)
			defer release()

			// While the first handoff is active this context cannot own another one.
			_, err = concurrency.AcquireUserSlot(c.Request.Context(), key.User.ID, key.User.Concurrency)
			require.ErrorIs(t, err, service.ErrUserSlotBatchBusy)
			if mode == "preflight" {
				err = billing.CheckBillingEligibility(c.Request.Context(), key.User, key, nil, nil, "")
				require.ErrorIs(t, err, service.ErrInsufficientBalance)
				release() // a handler returning before reserve still returns the credit
			} else {
				estimator := &countingEstimator{cost: 1, priced: mode != "unpriced"}
				if mode == "skip-estimate" {
					estimator.cost = 0
				}
				settle, reserveErr := reserveInflightBalance(c, billing, estimator, key, nil, tokenInflightEstimate("m", nil))
				settle()
				switch mode {
				case "skip-estimate":
					require.NoError(t, reserveErr)
				case "unknown":
					require.ErrorIs(t, reserveErr, service.ErrBillingServiceUnavailable)
				case "unpriced":
					require.ErrorIs(t, reserveErr, service.ErrBillingPriceUnavailable)
					require.NotErrorIs(t, reserveErr, service.ErrInsufficientBalance)
				default:
					require.ErrorIs(t, reserveErr, service.ErrInsufficientBalance)
				}
				require.Zero(t, cache.userReleaseCalls, "pacing is returned without releasing the Redis request slot")
			}
			second, err := concurrency.AcquireUserSlot(c.Request.Context(), key.User.ID, key.User.Concurrency)
			require.NoError(t, err, "the first handoff must not leave a local pacing credit live")
			require.True(t, second.Acquired)
			second.ReleaseFunc()
			release()
			require.Equal(t, 2, cache.userReleaseCalls)
		})
	}
}
