package service

import (
	"context"
	"errors"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

type summaryWalletStub struct{ UserRepository }

func (summaryWalletStub) WalletBalanceText(context.Context, int64) (string, error) {
	return "5.49749626", nil
}
func (summaryWalletStub) GetBalanceReservationSummary(context.Context, int64) (*BalanceReservationSummary, error) {
	return &BalanceReservationSummary{Balance: "5.49749626", Reserved: "5.49750833", Available: "-0.00001207", Count: 150}, nil
}

type summaryRedisStub struct {
	BillingCache
	err error
}

func (r *summaryRedisStub) ReadInflightHolds(context.Context, int64, int, int) (*BalanceHoldPage, error) {
	return &BalanceHoldPage{Reserved: "0.01000000", Count: 1}, r.err
}
func TestAdminHoldSummaryModes(t *testing.T) {
	cfg := &config.Config{}
	redis := &summaryRedisStub{}
	s := &adminServiceImpl{cfg: cfg, userRepo: summaryWalletStub{}, billingCacheService: &BillingCacheService{cache: redis}}
	summary, err := s.GetBalanceReservationSummary(t.Context(), 42)
	require.NoError(t, err)
	require.Equal(t, "disabled", summary.Mode)
	require.Equal(t, summary.Balance, summary.Available)
	cfg.Billing.InflightReservation.Enabled = true
	summary, err = s.GetBalanceReservationSummary(t.Context(), 42)
	require.NoError(t, err)
	require.Equal(t, "redis", summary.Mode)
	require.Equal(t, "5.48749626", summary.Available)
	redis.err = errors.New("unavailable")
	summary, err = s.GetBalanceReservationSummary(t.Context(), 42)
	require.Error(t, err)
	require.Nil(t, summary)
	cfg.Billing.InflightReservation.EnforceBalanceLimitOnFirstReservation = true
	summary, err = s.GetBalanceReservationSummary(t.Context(), 42)
	require.NoError(t, err)
	require.Equal(t, "postgres", summary.Mode)
	require.Equal(t, "-0.00001207", summary.Available)
	cfg.RunMode = config.RunModeSimple
	summary, err = s.GetBalanceReservationSummary(t.Context(), 42)
	require.NoError(t, err)
	require.Equal(t, "disabled", summary.Mode)
}

type batchWalletStub struct {
	UserRepository
	AdminHoldBatches
}

func TestAdminHoldBatchesWritableOnlyForDurableWallets(t *testing.T) {
	cfg := &config.Config{}
	svc := &adminServiceImpl{cfg: cfg, userRepo: &batchWalletStub{}}
	for _, tc := range []struct{ enabled, strict, simple, allowed bool }{
		{false, true, false, false}, {true, false, false, false}, {true, true, true, false}, {true, true, false, true},
	} {
		cfg.Billing.InflightReservation.Enabled = tc.enabled
		cfg.Billing.InflightReservation.EnforceBalanceLimitOnFirstReservation = tc.strict
		cfg.RunMode = ""
		if tc.simple {
			cfg.RunMode = config.RunModeSimple
		}
		require.Equal(t, tc.allowed, svc.CanWaiveBalanceHolds())
		require.NotNil(t, svc.HoldBatchReader())
		store, ok := svc.HoldBatches()
		require.Equal(t, tc.allowed, ok)
		require.Equal(t, tc.allowed, store != nil)
	}
}
