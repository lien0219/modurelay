package cryptorecharge

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/shopspring/decimal"
)

const (
	Asset        = "USDT"
	Network      = "USDT-TRC20"
	RateSource   = "CoinGecko"
	rateMaxAge   = 3 * time.Minute
	orderTTL     = 15 * time.Minute
	maxBaseCents = 1_000_000

	StatusPending    = "pending"
	StatusConfirming = "confirming"
	StatusCompleted  = "completed"
	StatusExpired    = "expired"
	StatusReview     = "needs_review"
)

var (
	ErrDisabled            = errors.New("crypto recharge is disabled")
	ErrRateUnavailable     = errors.New("fresh USDT/CNY rate unavailable")
	ErrInvalidAmount       = errors.New("invalid recharge amount")
	ErrBelowNetworkMin     = errors.New("amount below OKX deposit minimum")
	ErrQuoteChanged        = errors.New("quote changed; confirm the new amount")
	ErrNotReady            = errors.New("not accepting new recharge orders")
	ErrAddressesFull       = errors.New("no unused verified recharge address")
	ErrActiveOrder         = errors.New("a recharge order already needs attention")
	ErrNotFound            = errors.New("recharge order not found")
	ErrIdempotencyConflict = errors.New("request ID was already used for another quote")
	numericText            = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?$`)
)

type marketRate struct {
	Rate      decimal.Decimal
	UpdatedAt time.Time
}

func (r marketRate) fresh(now time.Time) bool {
	return r.Rate.IsPositive() && !r.UpdatedAt.After(now.Add(30*time.Second)) && now.Before(r.UpdatedAt.Add(rateMaxAge))
}

// PricingTerms records quantized gateway and credit amounts in their respective
// units (CNY cents and site-balance cents). The exchange rate only affects USDT.
type PricingTerms struct {
	PayableCents int64
	CreditCents  int64
}

type Quote struct {
	Network       string    `json:"network"`
	ID            string    `json:"id"`
	AmountCNY     string    `json:"amount_cny"`
	PayableCNY    string    `json:"payable_cny"`
	Credit        string    `json:"credit"`
	PayUSDT       string    `json:"pay_usdt"`
	Rate          string    `json:"rate"`
	Source        string    `json:"source"`
	RateUpdatedAt time.Time `json:"rate_updated_at"`
	ValidUntil    time.Time `json:"valid_until"`
	Provider      string    `json:"provider,omitempty"`
	Estimated     bool      `json:"estimated,omitempty"`
	PayUnits      int64     `json:"-"`
}

func parseUnits(input string, places int32) (int64, error) {
	if len(input) > 30 || !numericText.MatchString(input) {
		return 0, ErrInvalidAmount
	}
	v, err := decimal.NewFromString(input)
	if err != nil {
		return 0, ErrInvalidAmount
	}
	units := v.Shift(places)
	if !units.IsPositive() || !units.IsInteger() || !units.BigInt().IsInt64() {
		return 0, ErrInvalidAmount
	}
	return units.IntPart(), nil
}

func centsText(cents int64) string { return decimal.New(cents, -2).StringFixed(2) }

func usdtText(units int64) string { return decimal.New(units, -6).StringFixed(2) }

func makeQuote(userID, baseCents int64, terms PricingTerms, r marketRate, minUnits int64, now time.Time) (Quote, error) {
	if !r.fresh(now) {
		return Quote{}, ErrRateUnavailable
	}
	if baseCents <= 0 || baseCents > maxBaseCents || terms.PayableCents <= 0 || terms.CreditCents <= 0 {
		return Quote{}, ErrInvalidAmount
	}
	// CNY cents divided by CNY per USDT yields USDT cents. Use the remainder
	// instead of rounded division so an exact integer is never advanced a cent.
	cents, remainder := decimal.NewFromInt(terms.PayableCents).QuoRem(r.Rate, 0)
	if remainder.IsPositive() {
		cents = cents.Add(decimal.NewFromInt(1))
	}
	units := cents.Shift(4)
	if !units.IsPositive() || !units.BigInt().IsInt64() {
		return Quote{}, ErrInvalidAmount
	}
	if units.IntPart() < minUnits {
		return Quote{}, ErrBelowNetworkMin
	}
	rateText := r.Rate.String()
	revision := sha256.Sum256([]byte(fmt.Sprintf("%d/%d/%d/%d/%s/%d/%d", userID, baseCents, terms.PayableCents, terms.CreditCents, rateText, r.UpdatedAt.Unix(), minUnits)))
	return Quote{
		Network: tronNetwork, ID: fmt.Sprintf("%x", revision), AmountCNY: centsText(baseCents), PayableCNY: centsText(terms.PayableCents),
		Credit: centsText(terms.CreditCents), PayUSDT: usdtText(units.IntPart()), PayUnits: units.IntPart(),
		Rate: rateText, Source: RateSource, RateUpdatedAt: r.UpdatedAt, ValidUntil: r.UpdatedAt.Add(rateMaxAge),
	}, nil
}

type deposit struct {
	ID, Address, TxID, State string
	Time                     time.Time
	Units                    int64
}

func decideDeposit(order Order, items []deposit) (state, reason string) {
	if order.Status == StatusReview || order.Status == StatusCompleted || len(items) == 0 {
		return order.Status, ""
	}
	if len(items) != 1 {
		return StatusReview, "multiple_receipts"
	}
	d := items[0]
	if d.Time.Before(order.CreatedAt) || !d.Time.Before(order.ExpiresAt) {
		return StatusReview, "outside_order_window"
	}
	if d.Units != order.PayUnits {
		return StatusReview, "net_amount_mismatch"
	}
	switch d.State {
	case "0", "1":
		return StatusConfirming, ""
	case "2":
		return StatusCompleted, ""
	default:
		return StatusReview, "upstream_hold"
	}
}
