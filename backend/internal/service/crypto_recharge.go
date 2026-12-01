package service

import (
	"context"
	"database/sql"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/cryptorecharge"
	"github.com/Wei-Shaw/sub2api/internal/payment"
)

const SettingKeyCryptoRechargeEnabled = cryptorecharge.EnabledSettingKey

func (s *SettingService) cryptoRechargeEnabled(settings map[string]string) bool {
	return cryptorecharge.ResolveEnabledSetting(settings[SettingKeyCryptoRechargeEnabled], s.cfg != nil && s.cfg.CryptoRecharge.Enabled)
}

func ProvideCryptoRechargeService(cfg *config.Config, db *sql.DB, paymentConfig *PaymentConfigService, apiKeys *APIKeyService, vaultKey payment.EncryptionKey, billingCache *BillingCacheService) *cryptorecharge.Service {
	c := cfg.CryptoRecharge
	s := cryptorecharge.NewService(db, cryptorecharge.Options{
		Enabled: c.Enabled,
		OKXHost: c.OKXHost, OKXAPIKey: c.OKXAPIKey, OKXSecret: c.OKXSecret, OKXPassphrase: c.OKXPassphrase,
	}, paymentConfig.cryptoPricingTerms, apiKeys.InvalidateAuthCacheByUserID, func(ctx context.Context) (func(), bool) {
		lockCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		return tryAcquireSingletonLeaderLock(lockCtx, nil, db, "crypto_recharge_reconciliation", "", 0)
	})
	s.AttachControl(vaultKey, func(ctx context.Context, userID int64) error {
		// Use the outbox for a retryable balance fence, then invalidate auth
		// snapshots. This callback runs only after the credit commits.
		if err := invalidateUserBalanceCache(ctx, billingCache, userID); err != nil {
			return err
		}
		apiKeys.InvalidateAuthCacheByUserID(ctx, userID)
		return ctx.Err()
	})
	s.Start()
	return s
}

// cryptoPricingTerms shares existing balance pricing without creating a legacy
// payment order or interpreting USDT as a gateway fiat currency.
func (s *PaymentConfigService) cryptoPricingTerms(ctx context.Context, cents int64) (cryptorecharge.PricingTerms, error) {
	cfg, err := s.GetPaymentConfig(ctx)
	if err != nil {
		return cryptorecharge.PricingTerms{}, err
	}
	if cfg.BalanceDisabled {
		return cryptorecharge.PricingTerms{}, cryptorecharge.ErrDisabled
	}
	base := payment.MinorUnitToAmount(cents, "CNY")
	if (cfg.MinAmount > 0 && base < cfg.MinAmount) || (cfg.MaxAmount > 0 && base > cfg.MaxAmount) {
		return cryptorecharge.PricingTerms{}, cryptorecharge.ErrInvalidAmount
	}
	q := quoteRechargeBonus(cfg, base, "CNY")
	payableText, _, err := calculateCreateOrderPayAmount(q.PayBase, cfg.RechargeFeeRate, "CNY")
	if err != nil {
		return cryptorecharge.PricingTerms{}, cryptorecharge.ErrInvalidAmount
	}
	payable, err := payment.AmountToMinorUnit(payableText, "CNY")
	if err != nil {
		return cryptorecharge.PricingTerms{}, cryptorecharge.ErrInvalidAmount
	}
	credited, err := payment.AmountToMinorUnit(payment.FormatAmountForCurrency(q.Credited, "USD"), "USD")
	if err != nil {
		return cryptorecharge.PricingTerms{}, cryptorecharge.ErrInvalidAmount
	}
	return cryptorecharge.PricingTerms{PayableCents: payable, CreditCents: credited}, nil
}
