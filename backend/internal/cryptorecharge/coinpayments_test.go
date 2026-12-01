package cryptorecharge

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

const cpFixtureClient = "6a60a909-4d01-472d-b62c-0318a8cc797f"
const cpFixturePO = "8b41503e-d2c6-4c5a-bdba-ec166dade7f0"
const cpFixtureInvoice = "7eac6634-6533-4ea4-a935-e1f6c7c35574"
const cpFixtureAddress = "T9yD14Nj9j7xAB4dbGeiX9h8unkKHxuWwb" // only a synthetic test destination

func TestCoinPaymentsSignsExactRequestAndCreatesOneInvoice(t *testing.T) {
	for _, fixture := range []struct{ network, currency string }{
		{"trc20", cpTRC20},
		{"erc20", "4:0xdac17f958d2ee523a2206206994597c13d831ec7"},
		{"bep20", "35:0x55d398326f99059ff775485246999027b3197955"},
		{"polygon", "54:0xc2132d05d31c914a87c6611c10748aeb04b58e8f"},
		{"arbitrum", "64:0xfd086bc7cd5c481dcc9c85ebe478a1c0b69fcbb9"},
		{"solana", "55:Es9vMFrzaCERmJfrF4H2FYD4KCoNkY11McCe8BenwNYB"},
	} {
		t.Run(fixture.network, func(t *testing.T) { testCoinPaymentsCreate(t, fixture.network, fixture.currency) })
	}
}

func testCoinPaymentsCreate(t *testing.T, network, currency string) {
	t.Helper()
	c := coinPayments{host: "https://a-api.coinpayments.net", clientID: cpFixtureClient, secret: "test-secret"}
	c.now = func() time.Time { return time.Date(2026, 11, 30, 6, 30, 0, 0, time.UTC) }
	c.client = &http.Client{Transport: providerTestTransport(func(r *http.Request) (*http.Response, error) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		if r.Method != http.MethodPost || r.URL.String() != c.host+"/api/v2/merchant/invoices" ||
			r.Header.Get("X-CoinPayments-Client") != cpFixtureClient || r.Header.Get("X-CoinPayments-Timestamp") != "2026-11-30T06:30:00" ||
			r.Header.Get("X-CoinPayments-Signature") != coinPaymentsSignature(r.Method, r.URL.String(), cpFixtureClient, "2026-11-30T06:30:00", "test-secret", body) {
			t.Fatal("request not signed with the exact body/url/date")
		}
		var p map[string]json.RawMessage
		if err := json.Unmarshal(body, &p); err != nil {
			t.Fatal(err)
		}
		if string(p["poNumber"]) != `"`+cpFixturePO+`"` || string(p["invoiceId"]) != `"`+cpFixturePO+`"` || string(p["currency"]) != `"4373"` ||
			!strings.Contains(string(p["amount"]), `"total":"50.01"`) || !strings.Contains(string(p["payment"]), `"paymentCurrency":"`+currency+`"`) {
			t.Fatalf("bad checkout payload: %s", body)
		}
		return providerTestResponse(200, `{"invoices":[{"id":"`+cpFixtureInvoice+`"}]}`), nil
	})}
	id, err := c.create(context.Background(), uuid.MustParse(cpFixturePO), 5001, "payer@example.net", networks[network])
	if err != nil || id.String() != cpFixtureInvoice {
		t.Fatalf("invoice: %s, %v", id, err)
	}
}

func TestCoinPaymentsSignatureMatchesIndependentVector(t *testing.T) {
	const url = "https://a-api.coinpayments.net/api/v2/merchant/invoices?limit=2&q=fixture"
	if got := coinPaymentsSignature("GET", url, cpFixtureClient, "2026-11-30T06:30:00", "test-secret", nil); got != "Bd2Y9rE/J/DhBC4Hh926hSl7Pz/YQpR6bvoDOsC3NPg=" {
		t.Fatalf("signature: %s", got)
	}
}

func TestCoinPaymentsRejectsWrongInvoiceOrUnsafeCheckout(t *testing.T) {
	now := time.Date(2026, 11, 30, 6, 30, 0, 0, time.UTC)
	v := cpInvoice{ID: cpFixtureInvoice, PO: cpFixturePO, Integration: cpFixtureClient, Status: "Unpaid", Created: now,
		Currency: cpCurrency{ID: cpCNY}, Amount: cpInvoiceAmount{Total: "50.01"},
		Payments: []cpPayment{{CurrencyID: cpTRC20, Address: cpFixtureAddress, Expected: "7.552345", Active: true}}}
	v.PaymentExpiry = now.Add(30 * time.Minute)
	if err := validateCPInvoice(v, cpFixtureClient, uuid.MustParse(cpFixturePO), uuid.MustParse(cpFixtureInvoice), 5001, now); err != nil {
		t.Fatal(err)
	}
	v.PO = cpFixtureInvoice
	if err := validateCPInvoice(v, cpFixtureClient, uuid.MustParse(cpFixturePO), uuid.MustParse(cpFixtureInvoice), 5001, now); !errors.Is(err, errProviderData) {
		t.Fatal(err)
	}
}

func TestCoinPaymentsSettlementRequiresExactCompletedPayout(t *testing.T) {
	start := time.Date(2026, 11, 30, 6, 30, 0, 0, time.UTC)
	end := start.Add(15 * time.Minute)
	receiptTime := start.Add(time.Minute)
	baseline := cpInvoice{Status: "Completed", Payments: []cpPayment{{CurrencyID: cpTRC20, Address: cpFixtureAddress, Expected: "7.52", Actual: "7.520000",
		State: "Completed", Confirmed: receiptTime.Add(time.Minute), Completed: receiptTime.Add(2 * time.Minute), Confirmations: 10, Required: 10}}}
	cases := []struct {
		name   string
		mutate func(*cpInvoice, *cpPayout)
		want   bool
	}{
		{"exact transfer", func(*cpInvoice, *cpPayout) {}, true},
		{"paid is not merchant settled", func(i *cpInvoice, _ *cpPayout) { i.Status = "Paid" }, false},
		{"wrong chain", func(i *cpInvoice, _ *cpPayout) { i.Payments[0].CurrencyID = "other" }, false},
		{"underpay", func(i *cpInvoice, _ *cpPayout) { i.Payments[0].Actual = "7.519999" }, false},
		{"late", func(_ *cpInvoice, p *cpPayout) { p.Paid[0].PaidAt = end }, false},
		{"wrong payout currency", func(_ *cpInvoice, p *cpPayout) { p.DestinationCurrencyID = cpCNY }, false},
		{"two receipts", func(_ *cpInvoice, p *cpPayout) { p.Paid = append(p.Paid, p.Paid[0]) }, false},
		{"missing amount", func(_ *cpInvoice, p *cpPayout) { p.Paid[0].Amount = cpMoney{} }, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			i := baseline
			i.Payments = append([]cpPayment(nil), baseline.Payments...)
			p := cpPayout{Paid: []cpPaid{{Hash: strings.Repeat("1a", 32), Amount: cpMoney{CurrencyID: cpTRC20, Display: "7.52"}, PaidAt: receiptTime}},
				SourceCurrencyID: cpTRC20, DestinationCurrencyID: cpTRC20, CompletedID: "merchant-credit", Items: []cpPayoutItem{{Net: cpMoney{CurrencyID: cpTRC20, Display: "7.40"}}}}
			tc.mutate(&i, &p)
			if _, err := cpSettlement(networks[tronNetwork], i, p, cpFixtureAddress, decimal.NewFromInt(7_520_000), start, end); (err == nil) != tc.want {
				t.Fatalf("settlement: %v", err)
			}
		})
	}
}

func TestCoinPaymentsVerificationUsesMerchantCurrencyStatus(t *testing.T) {
	for _, status := range []string{"Enabled", "Disabled"} {
		t.Run(status, func(t *testing.T) {
			c := coinPayments{host: "https://a-api.coinpayments.net", clientID: cpFixtureClient, secret: "fixture-secret", now: time.Now}
			var calls int
			c.client = &http.Client{Transport: providerTestTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.URL.Path == "/api/v1/merchant/currencies" {
					return providerTestResponse(200, `{"items":[{"currency":{"id":"`+cpTRC20+`","decimalPlaces":6,"status":"active","capabilities":["payments"],"isEnabledForPayment":true},"switcherStatus":"`+status+`"}],"paging":null}`), nil
				}
				if r.URL.Path != cpInvoices {
					t.Fatalf("unexpected request: %s", r.URL.Path)
				}
				return providerTestResponse(200, `{"items":[],"paging":null}`), nil
			})}
			err := c.verify(context.Background(), []string{tronNetwork})
			if status == "Enabled" && (err != nil || calls != 2) {
				t.Fatalf("verified profile: calls=%d err=%v", calls, err)
			}
			if status == "Disabled" && !errors.Is(err, ErrNetworkUnavailable) {
				t.Fatalf("disabled currency treated as active: %v", err)
			}
		})
	}
}

func TestCoinPaymentsVerifiesEveryConfiguredNetworkAndPrecision(t *testing.T) {
	c := coinPayments{host: "https://a-api.coinpayments.net", clientID: cpFixtureClient, secret: "test-secret", now: time.Now}
	const bepID = "35:0x55d398326f99059ff775485246999027b3197955"
	raw := `{"items":[{"currency":{"id":"` + cpTRC20 + `","decimalPlaces":6,"status":"active","capabilities":["payments"]},"switcherStatus":"Enabled"},
        {"currency":{"id":"` + bepID + `","decimalPlaces":18,"status":"active","capabilities":["payments"]},"switcherStatus":"Enabled","payoutConfigurations":[{"currencyId":"` + bepID + `"}]}]}`
	c.client = &http.Client{Transport: providerTestTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/api/v1/merchant/currencies" {
			return providerTestResponse(200, raw), nil
		}
		if r.URL.Path != cpInvoices || r.Method != http.MethodGet {
			t.Fatalf("unexpected merchant operation %s %s", r.Method, r.URL.Path)
		}
		return providerTestResponse(200, `{"items":[]}`), nil
	})}
	if err := c.verify(t.Context(), []string{"trc20", "bep20"}); err != nil {
		t.Fatal(err)
	}
	if err := c.verify(t.Context(), []string{"trc20", "bep20", "solana"}); !errors.Is(err, ErrNetworkUnavailable) {
		t.Fatalf("missing Solana wasn't rejected: %v", err)
	}
	prior := raw
	raw = strings.Replace(raw, `"decimalPlaces":18`, `"decimalPlaces":6`, 1)
	if err := c.verify(t.Context(), []string{"bep20"}); !errors.Is(err, ErrNetworkUnavailable) {
		t.Fatalf("unsupported precision wasn't rejected: %v", err)
	}
	raw = strings.Replace(prior, `"currencyId":"`+bepID+`"`, `"currencyId":"`+cpTRC20+`"`, 1)
	if err := c.verify(t.Context(), []string{"bep20"}); !errors.Is(err, ErrNetworkUnavailable) {
		t.Fatalf("cross-chain payouts weren't rejected: %v", err)
	}
}

func TestCoinPaymentsRecoversExactPOAcrossShortPages(t *testing.T) {
	c := coinPayments{host: "https://a-api.coinpayments.net", clientID: cpFixtureClient, secret: "fixture-secret", now: time.Now}
	var calls int
	c.client = &http.Client{Transport: providerTestTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != http.MethodGet || r.URL.Query().Get("q") != cpFixturePO {
			t.Fatal("recovery must not send a new create")
		}
		switch r.URL.Query().Get("after") {
		case "":
			return providerTestResponse(200, `{"items":[{"poNumber":"not-the-order"}],"paging":{"after":"page-two"}}`), nil
		case "page-two":
			return providerTestResponse(200, `{"items":[{"id":"`+cpFixtureInvoice+`","poNumber":"`+cpFixturePO+`","merchantClientId":"`+cpFixtureClient+`"}],"paging":null}`), nil
		default:
			t.Fatal("unexpected or looping page cursor")
			return nil, errors.New("bad page")
		}
	})}
	id, err := c.recoverInvoice(context.Background(), uuid.MustParse(cpFixturePO), time.Now())
	if err != nil || id.String() != cpFixtureInvoice || calls != 2 {
		t.Fatalf("id=%s calls=%d err=%v", id, calls, err)
	}
}
