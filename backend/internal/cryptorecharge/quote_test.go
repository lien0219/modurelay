package cryptorecharge

import (
	"errors"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

func TestCryptoQuoteLocksExactAmountsAndExpires(t *testing.T) {
	now := time.Date(2026, 11, 30, 7, 30, 0, 0, time.UTC)
	r := marketRate{Rate: decimal.RequireFromString("6.65104179297"), UpdatedAt: now}
	terms := PricingTerms{PayableCents: 5000, CreditCents: 5000}
	q, err := makeQuote(41, 5000, terms, r, 1_000_000, now)
	if err != nil {
		t.Fatal(err)
	}
	if q.PayUSDT != "7.52" || q.PayUnits != 7_520_000 || q.Credit != "50.00" || q.Rate != "6.65104179297" {
		t.Fatalf("wrong locked terms: %+v", q)
	}
	next, err := makeQuote(42, 5000, terms, r, 1_000_000, now)
	if err != nil || next.ID == q.ID {
		t.Fatal("quote revision is not user-bound")
	}
	next, err = makeQuote(41, 5000, PricingTerms{PayableCents: 5000, CreditCents: 5500}, r, 1_000_000, now)
	if err != nil || next.ID == q.ID {
		t.Fatal("pricing terms changed without a new revision")
	}
	if _, err := makeQuote(41, 5000, terms, r, 1_000_000, now.Add(rateMaxAge)); !errors.Is(err, ErrRateUnavailable) {
		t.Fatalf("stale rate: %v", err)
	}
	if _, err := makeQuote(41, 5000, terms, r, 8_000_000, now); !errors.Is(err, ErrBelowNetworkMin) {
		t.Fatalf("below network minimum: %v", err)
	}
}

func TestCryptoDecimalParsingNeverRoundsTransferInput(t *testing.T) {
	for _, v := range []string{"1e3", "1.0000001", "-1", "0", " 1", "1/2"} {
		if _, err := parseUnits(v, 6); err == nil {
			t.Errorf("accepted %q", v)
		}
	}
	if n, err := parseUnits("7.520001", 6); err != nil || n != 7_520_001 {
		t.Fatalf("got %d, %v", n, err)
	}
}

func TestCryptoDepositDecisionRequiresOneExactOnTimeSuccessfulReceipt(t *testing.T) {
	now := time.Date(2026, 11, 30, 7, 0, 0, 0, time.UTC)
	order := Order{Status: StatusPending, PayUnits: 7_520_000, CreatedAt: now, ExpiresAt: now.Add(15 * time.Minute)}
	good := deposit{ID: "123", Units: order.PayUnits, Time: now.Add(time.Minute), State: "2"}
	waiting := good
	waiting.State = "1"
	late := good
	late.Time = order.ExpiresAt.Add(time.Millisecond)
	early := good
	early.Time = now.Add(-time.Millisecond)
	short := good
	short.Units--
	held := good
	held.State = "17"
	expired := order
	expired.Status = StatusExpired
	reviewed := order
	reviewed.Status = StatusReview
	cases := []struct {
		name  string
		order Order
		items []deposit
		want  string
	}{
		{"no record", order, nil, StatusPending},
		{"credited but not final", order, []deposit{waiting}, StatusConfirming},
		{"final", order, []deposit{good}, StatusCompleted},
		{"observed within order, confirmation after timeout", expired, []deposit{good}, StatusCompleted},
		{"late", order, []deposit{late}, StatusReview},
		{"before order", order, []deposit{early}, StatusReview},
		{"one micro short", order, []deposit{short}, StatusReview},
		{"two transfers", order, []deposit{good, good}, StatusReview},
		{"upstream hold", order, []deposit{held}, StatusReview},
		{"manual hold cannot auto-release", reviewed, []deposit{good}, StatusReview},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got, _ := decideDeposit(tc.order, tc.items); got != tc.want {
				t.Fatalf("got %s, want %s", got, tc.want)
			}
		})
	}
}
