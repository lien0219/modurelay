package cryptorecharge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

const fixtureBalanceDisabledSetting = "BALANCE_PAYMENT_DISABLED"

func TestMissingOldMerchantInvoiceDoesNotKeepMerchantClosed(t *testing.T) {
	ctx := t.Context()
	db := cryptoTestDB(t, ctx)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := db.ExecContext(ctx, `INSERT INTO users(id,email) VALUES (1,'payer@example.net'),(2,'second@example.net'); UPDATE settings SET value='true' WHERE key='crypto_recharge_enabled'`)
	must(err)
	s := NewService(db, Options{}, func(_ context.Context, base int64) (PricingTerms, error) { return PricingTerms{base, base}, nil }, nil, nil)
	s.AttachControl(bytes.Repeat([]byte{0x43}, 32), nil)
	c := s.Control()
	p, err := c.SaveProfile(ctx, 1, ProfileInput{Provider: ProviderCoinPayments, Name: "Fixture store", Region: "a", ClientID: cpFixtureClient,
		ClientSecret: "fixture-secret", MinCNY: "1", MaxCNY: "100", DailyCNY: "200", PilotUserIDs: []int64{1, 2}})
	must(err)
	invoiceStatus, merchantStatus := http.StatusNotFound, http.StatusOK
	c.http = &http.Client{Transport: providerTestTransport(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Path {
		case "/api/v1/merchant/currencies":
			return providerTestResponse(merchantStatus, fmt.Sprintf(`{"items":[{"currency":{"id":%q,"status":"active","decimalPlaces":6,"capabilities":["payments"]},"switcherStatus":"enabled"}]}`, cpTRC20)), nil
		case cpInvoices:
			return providerTestResponse(merchantStatus, `{"items":[]}`), nil
		case cpInvoices + "/" + cpFixtureInvoice:
			return providerTestResponse(invoiceStatus, `{}`), nil
		default:
			return nil, fmt.Errorf("unexpected fixture path %s", req.URL.Path)
		}
	})}
	must(c.VerifyProfile(ctx, 1, p.ID))
	must(c.SetAdmission(ctx, 1, p.ID, admissionPilot))
	must(s.store.saveRate(ctx, marketRate{decimal.RequireFromString("6.65"), time.Now()}))
	id := uuid.New()
	_, err = db.ExecContext(ctx, `INSERT INTO crypto_recharge_merchant_orders
		(id,user_id,request_id,quote_id,profile_id,invoice_id,amount_cny_cents,payable_cny_cents,credit_cents,pay_units,estimate_units,rate,rate_updated_at,address,status,created_at,expires_at,submitted_at,next_check)
		VALUES($1,1,$2,'fixture',$3,$4,5000,5000,5000,7520000,7520000,6.65,now(),$5,'expired',now()-interval '4 days',now()-interval '3 days',now()-interval '4 days',now())`,
		id, uuid.New(), p.ID, cpFixtureInvoice, cpFixtureAddress)
	must(err)
	for i, status := range []int{404, 404, 503, 404, 404, 404} {
		invoiceStatus = status
		_, err = db.ExecContext(ctx, `UPDATE crypto_recharge_merchant_orders SET next_check=now() WHERE id=$1`, id)
		must(err)
		active, mode, err := c.active(ctx)
		must(err)
		must(c.reconcileMerchant(ctx, s, active, mode))
		row, err := c.merchantByID(ctx, id)
		must(err)
		if i < 5 && row.Status != StatusExpired {
			t.Fatalf("attempt %d (%d): prematurely moved to %s", i+1, status, row.Status)
		}
		if status == 503 {
			active, _, err = c.active(ctx)
			must(err)
			if active.Healthy {
				t.Fatal("gateway outage must keep new orders closed")
			}
		}
	}
	row, err := c.merchantByID(ctx, id)
	must(err)
	var queued bool
	var balance string
	must(db.QueryRowContext(ctx, `SELECT next_check IS NOT NULL,(SELECT balance::text FROM users WHERE id=1) FROM crypto_recharge_merchant_orders WHERE id=$1`, id).Scan(&queued, &balance))
	if row.Status != StatusReview || row.ReviewReason != "invoice_not_found" || queued || row.Address != cpFixtureAddress || row.invoice.UUID.String() != cpFixtureInvoice || balance != "0.00000000" {
		t.Fatalf("missing invoice did not retain evidence in uncredited manual review: status=%s reason=%s queued=%v balance=%s", row.Status, row.ReviewReason, queued, balance)
	}
	merchantStatus = http.StatusUnauthorized
	if err := c.VerifyProfile(ctx, 1, p.ID); !errors.Is(err, ErrVerificationRequired) {
		t.Fatalf("invalid merchant credentials should still fail closed: %v", err)
	}
	merchantStatus = http.StatusOK
	// A fresh worker health check, not an administrator changing the mode,
	// should reopen the healthy merchant after the lone incident is removed.
	_, err = db.ExecContext(ctx, `UPDATE crypto_recharge_profiles SET checked_at=now()-interval '65 seconds' WHERE id=$1`, p.ID)
	must(err)
	active, mode, err := c.active(ctx)
	must(err)
	must(c.reconcileMerchant(ctx, s, active, mode))
	active, mode, err = c.active(ctx)
	must(err)
	if !active.Healthy || mode != admissionPilot {
		t.Fatalf("mode %s did not recover with a working merchant: healthy=%v", mode, active.Healthy)
	}
	q, err := s.Quote(ctx, 2, "50", "")
	must(err)
	request := uuid.NewString()
	other, err := s.CreateOrder(ctx, 2, "50", request, q.ID, "")
	if err != nil || other.Status != StatusPreparing {
		t.Fatalf("unrelated user could not order after merchant recovered: %v", err)
	}
	_, err = db.ExecContext(ctx, `UPDATE settings SET value='true' WHERE key=$1`, fixtureBalanceDisabledSetting)
	must(err)
	if _, err := c.claimSubmission(ctx, s.store, uuid.MustParse(other.ID)); !errors.Is(err, ErrDisabled) {
		t.Fatalf("reserved order must not submit after the balance switch closes: %v", err)
	}
	retry, err := s.CreateOrder(ctx, 2, "50", request, q.ID, "")
	if err != nil || retry.ID != other.ID {
		t.Fatalf("existing merchant request was lost on disable: %v", err)
	}
}

func TestOKXReconcileBoundsAccountHistoryAndStillRecordsLateDeposits(t *testing.T) {
	ctx := t.Context()
	db := cryptoTestDB(t, ctx)
	now := time.Now().UTC().Truncate(time.Millisecond)
	created := now.Add(-30 * time.Minute)
	expires := created.Add(15 * time.Minute)
	if _, err := db.ExecContext(ctx, `INSERT INTO users(id) VALUES (1)`); err != nil {
		t.Fatal(err)
	}
	id := uuid.New()
	if _, err := db.ExecContext(ctx, `INSERT INTO crypto_recharge_orders
		(id,user_id,request_id,quote_id,amount_cny_cents,payable_cny_cents,credit_cents,pay_units,rate,rate_updated_at,address,status,created_at,expires_at)
		VALUES($1,1,$2,'fixture',5000,5000,5000,7520000,6.65,$3,$4,'expired',$3,$5)`, id, uuid.New(), created, cpFixtureAddress, expires); err != nil {
		t.Fatal(err)
	}
	s := NewService(db, Options{OKXAPIKey: "fixture", OKXSecret: "fixture", OKXPassphrase: "fixture"}, nil, nil, nil)
	s.sources.now = func() time.Time { return now }
	s.sources.pagePause = 0
	reads := 0
	s.sources.client.Transport = providerTestTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path != "/api/v5/asset/deposit-history" {
			return nil, fmt.Errorf("unexpected fixture path %s", req.URL.Path)
		}
		reads++
		var page []historyItem
		if reads == 1 {
			page = append(page, historyItem{Asset: Asset, Chain: Network, Address: cpFixtureAddress, Amount: "7.52", ID: "fixture-late",
				TxID: strings.Repeat("a", 64), Timestamp: strconv.FormatInt(expires.Add(time.Second).UnixMilli(), 10), State: "2"})
		}
		// Full pages of older, unrelated account history. The order scope
		// is already exhausted on page one, even though that page is full.
		for i := len(page); i < historyPageSize; i++ {
			stamp := created.Add(-time.Hour).Add(-time.Duration(reads*historyPageSize+i) * time.Second)
			page = append(page, historyItem{Timestamp: strconv.FormatInt(stamp.UnixMilli(), 10)})
		}
		body, err := json.Marshal(map[string]any{"code": "0", "data": page})
		return providerTestResponse(200, string(body)), err
	})
	if err := s.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	o, err := s.Order(ctx, 1, id.String())
	if err != nil || o.Status != StatusReview || o.ReviewReason != "outside_order_window" || reads != 1 {
		t.Fatalf("expected scoped scan to retain a late deposit for review: status=%s reason=%s reads=%d err=%v", o.Status, o.ReviewReason, reads, err)
	}
}

func TestClosedCheckoutDoesNotClaimMarketRefresh(t *testing.T) {
	ctx := t.Context()
	db := cryptoTestDB(t, ctx)
	if _, err := db.ExecContext(ctx, `UPDATE settings SET value='true' WHERE key='crypto_recharge_enabled'`); err != nil {
		t.Fatal(err)
	}
	s := NewService(db, Options{}, nil, nil, nil)
	s.AttachControl(nil, nil)
	reads := 0
	s.sources.client.Transport = providerTestTransport(func(*http.Request) (*http.Response, error) {
		reads++
		return providerTestResponse(200, fmt.Sprintf(`{"tether":{"cny":6.65,"last_updated_at":%d}}`, time.Now().Unix())), nil
	})
	assertNoMarket := func(s *Service, user int64, want string) {
		t.Helper()
		a, err := s.Availability(ctx, user)
		var claimed bool
		if dbErr := db.QueryRowContext(ctx, `SELECT rate_requested_at IS NOT NULL FROM crypto_recharge_runtime WHERE id=1`).Scan(&claimed); dbErr != nil {
			t.Fatal(dbErr)
		}
		if err != nil || a.AcceptingOrders || a.Reason != want || a.Rate != "" || reads != 0 || claimed {
			t.Fatalf("ineligible checkout touched market: want=%s status=%s rate=%s reads=%d claimed=%v err=%v", want, a.Reason, a.Rate, reads, claimed, err)
		}
	}
	assertNoMarket(s, 1, "paused")
	legacy := NewService(db, Options{AcceptingOrders: true, Addresses: cpFixtureAddress, PilotUserIDs: "1",
		OKXAPIKey: "fixture", OKXSecret: "fixture", OKXPassphrase: "fixture"}, nil, nil, nil)
	legacy.sources.client = s.sources.client
	assertNoMarket(legacy, 2, "pilot_only")
	assertNoMarket(legacy, 1, "reconciliation_unavailable")
}

func TestBalanceRechargeSettingClosesAllNewChainCheckoutPaths(t *testing.T) {
	ctx := t.Context()
	db := cryptoTestDB(t, ctx)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := db.ExecContext(ctx, `INSERT INTO users(id) VALUES(1),(2); UPDATE settings SET value='true' WHERE key='crypto_recharge_enabled'`)
	must(err)
	setDisabled := func(disabled bool) {
		_, err := db.ExecContext(ctx, `UPDATE settings SET value=$2 WHERE key=$1`, fixtureBalanceDisabledSetting, strconv.FormatBool(disabled))
		must(err)
	}
	price := func(_ context.Context, base int64) (PricingTerms, error) { return PricingTerms{base, base}, nil }
	s := NewService(db, Options{AcceptingOrders: true, Addresses: cpFixtureAddress, PilotUserIDs: "1,2",
		OKXAPIKey: "fixture", OKXSecret: "fixture", OKXPassphrase: "fixture"}, price, nil, nil)
	must(s.store.saveRate(ctx, marketRate{decimal.RequireFromString("6.65"), time.Now()}))
	must(s.store.saveGate(ctx, s.poolHash, 1_000_000))
	s.sources.client.Transport = providerTestTransport(func(*http.Request) (*http.Response, error) {
		t.Error("disabled balance checkout contacted a provider")
		return nil, errProviderNetwork
	})
	q1, err := s.Quote(ctx, 1, "50", "")
	must(err)
	q2, err := s.Quote(ctx, 2, "50", "")
	must(err)
	s.price = func(ctx context.Context, base int64) (PricingTerms, error) {
		// Simulate a setting update between preflight and the write.
		setDisabled(true)
		return price(ctx, base)
	}
	if _, err := s.CreateOrder(ctx, 1, "50", uuid.NewString(), q1.ID, ""); !errors.Is(err, ErrDisabled) {
		t.Fatalf("in-flight order ignored balance disable: %v", err)
	}
	s.price = price
	if _, err := s.Availability(ctx, 1); !errors.Is(err, ErrDisabled) {
		t.Errorf("availability did not honor balance disable: %v", err)
	}
	if _, err := s.Quote(ctx, 1, "50", ""); !errors.Is(err, ErrDisabled) {
		t.Errorf("quote did not honor balance disable: %v", err)
	}
	setDisabled(false)
	request := uuid.NewString()
	original, err := s.CreateOrder(ctx, 1, "50", request, q1.ID, "")
	must(err)
	setDisabled(true)
	migration, err := migrations.FS.ReadFile("303_chain_recharge_balance_gate.sql")
	must(err)
	_, err = db.ExecContext(ctx, string(migration))
	must(err)
	if _, err := s.CreateOrder(ctx, 2, "50", uuid.NewString(), q2.ID, ""); !errors.Is(err, ErrDisabled) {
		t.Fatalf("new order did not honor balance disable: %v", err)
	}
	retry, err := s.CreateOrder(ctx, 1, "50", request, q1.ID, "")
	if err != nil || retry.ID != original.ID {
		t.Fatalf("idempotent read of prior order failed: %+v %v", retry, err)
	}
	rows, err := s.CheckoutOrders(ctx, 1, uuid.Nil)
	if err != nil || len(rows) != 1 || rows[0].ID != original.ID {
		t.Fatalf("old checkout order hidden by balance policy: %+v %v", rows, err)
	}
}
