package cryptorecharge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestMerchantPostgresReserveStopAndSettleExactlyOnce(t *testing.T) {
	db := cryptoTestDB(t, t.Context())
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := db.ExecContext(ctx, `INSERT INTO users(id,email) VALUES(1,'payer@example.net'),(2,'two@example.net'); UPDATE settings SET value='true' WHERE key='crypto_recharge_enabled'`)
	must(err)
	s := NewService(db, Options{}, func(_ context.Context, amount int64) (PricingTerms, error) { return PricingTerms{amount, amount}, nil }, nil, nil)
	s.AttachControl(bytes.Repeat([]byte{0x43}, 32), nil)
	c := s.Control()
	p, err := c.SaveProfile(ctx, 1, ProfileInput{Provider: ProviderCoinPayments, Name: "Fixture store", Region: "a", ClientID: cpFixtureClient, ClientSecret: "fixture-secret", MinCNY: "1", MaxCNY: "100", DailyCNY: "200", PilotUserIDs: []int64{1, 2}})
	must(err)
	_, err = db.ExecContext(ctx, `UPDATE crypto_recharge_profiles SET healthy=true,checked_at=now() WHERE id=$1`, p.ID)
	must(err)
	if err = c.SetAdmission(ctx, 1, p.ID, "public"); !errors.Is(err, ErrLiveTrialRequired) {
		t.Fatalf("public before real trials: %v", err)
	}
	must(c.SetAdmission(ctx, 1, p.ID, "pilot"))
	must(s.store.saveRate(ctx, marketRate{decimal.RequireFromString("6.65"), time.Now()}))
	q, err := s.Quote(ctx, 1, "50", "")
	must(err)
	key := uuid.NewString()
	o, err := s.CreateOrder(ctx, 1, "50", key, q.ID, "")
	must(err)
	if o.Status != StatusPreparing || o.Address != "" {
		t.Fatalf("exposed instructions before binding: %+v", o)
	}
	again, err := s.CreateOrder(ctx, 1, "50", key, q.ID, "")
	must(err)
	if again.ID != o.ID {
		t.Fatal("retry reserved a second order")
	}
	if _, err = s.Order(ctx, 2, o.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("owner check: %v", err)
	}
	id := uuid.MustParse(o.ID)
	_, err = c.claimSubmission(ctx, s.store, id)
	must(err)
	if _, err = c.claimSubmission(ctx, s.store, id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("indeterminate submission could be replayed: %v", err)
	}
	q2, err := s.Quote(ctx, 2, "50", "")
	must(err)
	must(c.SetAdmission(ctx, 1, uuid.Nil, "off"))
	if _, err = s.CreateOrder(ctx, 2, "50", uuid.NewString(), q2.ID, ""); !errors.Is(err, ErrNotReady) {
		t.Fatalf("stop admitted a new order: %v", err)
	}
	m, err := c.merchantByID(ctx, id)
	must(err)
	m.invoice = uuid.NullUUID{UUID: uuid.MustParse(cpFixtureInvoice), Valid: true}
	must(c.rememberInvoice(ctx, m))
	must(c.publishInstructions(ctx, m, cpFixtureAddress, decimal.NewFromInt(7_520_000), o.ExpiresAt))
	m, err = c.merchantByID(ctx, id)
	must(err)
	r := merchantReceipt{txHash: "1234567890abcdef1234567890abcdef1234567890abcdef1234567890abcdef", units: decimal.NewFromInt(7_520_000), net: decimal.NewFromInt(7_400_000), received: o.CreatedAt.Add(time.Second)}
	_, err = db.ExecContext(ctx, `UPDATE users SET balance=990 WHERE id=1`)
	must(err)
	if err = c.credit(ctx, m, r); err == nil {
		t.Fatal("balance constraint should roll the full transaction back")
	}
	_, err = db.ExecContext(ctx, `UPDATE users SET balance=0 WHERE id=1`)
	must(err)
	must(c.credit(ctx, m, r))
	must(c.credit(ctx, m, r))
	var balance, total string
	var count int
	must(db.QueryRowContext(ctx, `SELECT balance::text,total_recharged::text,(SELECT count(*) FROM crypto_recharge_credit_outbox) FROM users WHERE id=1`).Scan(&balance, &total, &count))
	if balance != "50.00000000" || total != "0.00000000" || count != 1 {
		t.Fatalf("balance=%s total=%s outbox=%d", balance, total, count)
	}
}

func TestMerchantNetworksAndDashboardUseVerifiedSettlement(t *testing.T) {
	ctx := t.Context()
	db := cryptoTestDB(t, ctx)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := db.ExecContext(ctx, `INSERT INTO users(id,email) VALUES(1,'payer@example.net'),(2,'other@example.net');
        UPDATE settings SET value='true' WHERE key='crypto_recharge_enabled'`)
	must(err)
	s := NewService(db, Options{}, func(_ context.Context, amount int64) (PricingTerms, error) { return PricingTerms{amount, amount}, nil }, nil, nil)
	s.AttachControl(bytes.Repeat([]byte{0x52}, 32), nil)
	c := s.Control()
	p, err := c.SaveProfile(ctx, 1, ProfileInput{Provider: ProviderCoinPayments, Name: "Fixture multichain", Region: "a", ClientID: cpFixtureClient,
		ClientSecret: "fixture-secret", MinCNY: "1", MaxCNY: "500", DailyCNY: "900", PilotUserIDs: []int64{1, 2}, Networks: []string{"trc20", "bep20"}})
	must(err)
	_, err = db.ExecContext(ctx, `UPDATE crypto_recharge_profiles SET healthy=true,checked_at=now() WHERE id=$1`, p.ID)
	must(err)
	must(c.SetAdmission(ctx, 1, p.ID, admissionPilot))
	must(s.store.saveRate(ctx, marketRate{decimal.RequireFromString("6.65"), time.Now()}))
	bep, err := s.Quote(ctx, 1, "166", "bep20")
	must(err)
	tron, err := s.Quote(ctx, 1, "166", "")
	must(err)
	if bep.ID == tron.ID || bep.Network != "bep20" {
		t.Fatalf("quote was not network bound: %+v %+v", bep, tron)
	}
	if _, err = s.CreateOrder(ctx, 1, "166", uuid.NewString(), bep.ID, "trc20"); !errors.Is(err, ErrQuoteChanged) {
		t.Fatalf("mixed quote %v", err)
	}
	if _, err = s.Quote(ctx, 1, "166", "erc20"); !errors.Is(err, ErrNetworkUnavailable) {
		t.Fatalf("unconfigured network %v", err)
	}
	key := uuid.NewString()
	o, err := s.CreateOrder(ctx, 1, "166", key, bep.ID, "bep20")
	must(err)
	if _, err = s.CreateOrder(ctx, 1, "166", key, bep.ID, "trc20"); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("network changed on retry: %v", err)
	}
	id := uuid.MustParse(o.ID)
	if err = c.ScheduleReconcile(ctx, 9, id); !errors.Is(err, ErrReconcileNotAvailable) {
		t.Fatalf("unsubmitted order was requeued: %v", err)
	}
	_, err = c.claimSubmission(ctx, s.store, id)
	must(err)
	must(c.SetAdmission(ctx, 1, uuid.Nil, admissionOff))
	must(c.ScheduleReconcile(ctx, 9, id))
	m, err := c.merchantByID(ctx, id)
	must(err)
	if !m.submitted.Valid || m.invoice.Valid {
		t.Fatal("recheck reset the submission guard")
	}
	m.invoice = uuid.NullUUID{UUID: uuid.New(), Valid: true}
	must(c.rememberInvoice(ctx, m))
	due := decimal.RequireFromString("24965432109876543210")
	net := decimal.RequireFromString("24965432109876543209")
	must(c.publishInstructions(ctx, m, "0x12345678901234567890123456789012345678ab", due, m.ExpiresAt))
	m, err = c.merchantByID(ctx, id)
	must(err)
	open, err := s.CheckoutOrders(ctx, 1, uuid.Nil)
	must(err)
	if len(open) != 1 || open[0].Network != "bep20" || open[0].PayUSDT != "24.96543210987654321" {
		t.Fatalf("wrong checkout order: %+v", open)
	}
	before, err := c.Dashboard(ctx, 7, "Asia/Shanghai")
	must(err)
	if before.Period.Orders != 0 || before.Period.ReceivedUSDT != "0" {
		t.Fatalf("unsettled amount in dashboard: %+v", before.Period)
	}
	must(c.credit(ctx, m, merchantReceipt{txHash: strings.Repeat("a", 64), units: due, net: net, received: m.CreatedAt}))
	after, err := c.Dashboard(ctx, 7, "Asia/Shanghai")
	must(err)
	if after.Today.Orders != 1 || after.Period.ReceivedUSDT != "24.96543210987654321" || after.Period.NetUSDT != "24.965432109876543209" || after.Period.CreditedUSD != "166.00" || len(after.Networks) != 1 || after.Networks[0].Network != "bep20" {
		t.Fatalf("unexpected settlement totals: %+v", after)
	}
	detail, err := c.AdminOrderDetail(ctx, id)
	must(err)
	if detail.TxHash != strings.Repeat("a", 64) || len(detail.Events) != 1 || detail.Events[0].Actor != 9 || detail.CanReconcile {
		t.Fatalf("unexpected admin detail: %+v", detail)
	}
	if err = c.ScheduleReconcile(ctx, 9, id); !errors.Is(err, ErrReconcileNotAvailable) {
		t.Fatalf("completed order was requeued: %v", err)
	}
	rows, total, err := c.AdminOrderHistory(ctx, HistoryFilter{Page: 1, PageSize: 10, Keyword: "payer@example.net", Network: "bep20"})
	must(err)
	if total != 1 || len(rows) != 1 || rows[0].ID != o.ID {
		t.Fatalf("unexpected exact admin search: %d %+v", total, rows)
	}
	_, err = db.ExecContext(ctx, `WITH additional AS (
        INSERT INTO crypto_recharge_merchant_orders(id,user_id,request_id,quote_id,profile_id,invoice_id,amount_cny_cents,payable_cny_cents,credit_cents,pay_units,estimate_units,
            rate,rate_updated_at,status,created_at,expires_at,completed_at,network)
        SELECT gen_random_uuid(),2,gen_random_uuid(),'already credited fixture',$1,gen_random_uuid(),16600,16600,16600,24965432109876543210,24970000,
            6.65,now(),'completed',now()-interval '2 min',now()-interval '1 min',now()-interval '90 sec','bep20' RETURNING id
    ) INSERT INTO crypto_recharge_merchant_receipts(network,tx_hash,order_id,gross_units,net_units,received_at)
      SELECT 'bep20',repeat('b',64),id,24965432109876543210,24965432109876543209,now()-interval '90 sec' FROM additional`, p.ID)
	must(err)
	if err = c.SetAdmission(ctx, 1, p.ID, admissionPublic); !errors.Is(err, ErrLiveTrialRequired) {
		t.Fatalf("BEP20 settlement could unlock TRC20: %v", err)
	}
}

func TestMerchantPostgresLostCreateRecoveredAndWebhookOnlyWakes(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	db := cryptoTestDB(t, ctx)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := db.ExecContext(ctx, `INSERT INTO users(id,email) VALUES(1,'payer@example.net'); UPDATE settings SET value='true' WHERE key='crypto_recharge_enabled'`)
	must(err)
	s := NewService(db, Options{}, func(_ context.Context, amount int64) (PricingTerms, error) { return PricingTerms{amount, amount}, nil }, nil, nil)
	invalidateCalls := 0
	s.AttachControl(bytes.Repeat([]byte{0x52}, 32), func(_ context.Context, user int64) error {
		if user != 1 {
			t.Fatalf("cache invalidation for another user: %d", user)
		}
		invalidateCalls++
		if invalidateCalls == 1 {
			return errors.New("cache temporarily unavailable")
		}
		return nil
	})
	c := s.Control()
	p, err := c.SaveProfile(ctx, 1, ProfileInput{Provider: ProviderCoinPayments, Name: "Fixture store", Region: "a", ClientID: cpFixtureClient, ClientSecret: "fixture-secret", WebhookOrigin: "https://merchant.example.net", MinCNY: "1", MaxCNY: "100", DailyCNY: "200", PilotUserIDs: []int64{1}})
	must(err)
	var o Order
	remoteStatus := "Unpaid"
	posts, payoutReads := 0, 0
	txHash := strings.Repeat("a1", 32)
	respond := func(value any) *http.Response {
		data, e := json.Marshal(value)
		must(e)
		return providerTestResponse(200, string(data))
	}
	c.http = &http.Client{Transport: providerTestTransport(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Path {
		case "/api/v1/merchant/currencies":
			return providerTestResponse(200, fmt.Sprintf(`{"items":[{"currency":{"id":%q,"decimalPlaces":6,"status":"active","capabilities":["payments"]},"switcherStatus":"Enabled","payoutConfigurations":[{"currencyId":%q}]}],"paging":null}`, cpTRC20, cpTRC20)), nil
		case cpInvoices:
			if req.Method == http.MethodPost {
				posts++
				return nil, errors.New("response was lost")
			}
			if o.ID == "" {
				return providerTestResponse(200, `{"items":[]}`), nil
			}
			if req.URL.Query().Get("q") != o.ID {
				t.Fatal("recovery must search the exact local order number")
			}
			return respond(map[string]any{"items": []cpInvoice{{ID: cpFixtureInvoice, PO: o.ID, Integration: cpFixtureClient}}}), nil
		case cpInvoices + "/" + cpFixtureInvoice:
			actual := "0"
			if remoteStatus != "Unpaid" {
				actual = "7.52"
			}
			return respond(cpInvoice{ID: cpFixtureInvoice, PO: o.ID, Integration: cpFixtureClient, Status: remoteStatus, Created: o.CreatedAt,
				Currency: cpCurrency{ID: cpCNY}, Amount: cpInvoiceAmount{Total: "50.00"}, PaymentExpiry: o.CreatedAt.Add(time.Hour),
				Payments: []cpPayment{{CurrencyID: cpTRC20, Address: cpFixtureAddress, Expected: "7.52", Actual: actual,
					State: remoteStatus, Active: remoteStatus == "Unpaid", Confirmed: o.CreatedAt.Add(2 * time.Second), Completed: o.CreatedAt.Add(3 * time.Second), Confirmations: 10, Required: 10}}}), nil
		case cpInvoices + "/" + cpFixtureInvoice + "/payouts":
			payoutReads++
			return respond(cpPayout{Paid: []cpPaid{{Hash: txHash, Amount: cpMoney{CurrencyID: cpTRC20, Display: "7.52", Value: "7520000"}, PaidAt: o.CreatedAt.Add(time.Second)}},
				SourceCurrencyID: cpTRC20, DestinationCurrencyID: cpTRC20, CompletedID: "payout-one", Items: []cpPayoutItem{{Net: cpMoney{CurrencyID: cpTRC20, Display: "7.50", Value: "7500000"}}}}), nil
		}
		t.Fatalf("unexpected merchant path %s", req.URL.Path)
		return nil, errors.New("unexpected mock request")
	})}
	must(c.VerifyProfile(ctx, 1, p.ID))
	must(c.SetAdmission(ctx, 1, p.ID, "pilot"))
	must(s.store.saveRate(ctx, marketRate{decimal.RequireFromString("6.65"), time.Now()}))
	q, err := s.Quote(ctx, 1, "50", "")
	must(err)
	if !q.Estimated || q.Provider != ProviderCoinPayments {
		t.Fatalf("expected market estimate: %+v", q)
	}
	o, err = s.CreateOrder(ctx, 1, "50", uuid.NewString(), q.ID, "")
	must(err)
	id := uuid.MustParse(o.ID)
	m, err := c.merchantByID(ctx, id)
	must(err)
	if err = c.processMerchant(ctx, s.store, m); !errors.Is(err, errProviderNetwork) {
		t.Fatalf("expected lost create response, got %v", err)
	}
	must(c.SetAdmission(ctx, 1, uuid.Nil, "off"))
	m, err = c.merchantByID(ctx, id)
	must(err)
	if !m.submitted.Valid || m.invoice.Valid {
		t.Fatal("unknown result was not durably fenced")
	}
	must(c.processMerchant(ctx, s.store, m))
	m, err = c.merchantByID(ctx, id)
	must(err)
	if posts != 1 || m.Status != StatusPending || m.Address != cpFixtureAddress || m.PayUSDT != "7.52" || !m.ExpiresAt.Equal(o.CreatedAt.Add(time.Hour)) {
		t.Fatalf("wrong recovery: posts=%d order=%+v", posts, m)
	}

	callback := func(label string, wantError bool) {
		body := []byte(fmt.Sprintf(`{"type":%q,"invoice":{"id":%q,"poNumber":%q,"merchantClientId":%q}}`, label, cpFixtureInvoice, o.ID, cpFixtureClient))
		h := http.Header{}
		stamp := time.Now().UTC().Format(cpTimestamp)
		h.Set("X-CoinPayments-Client", cpFixtureClient)
		h.Set("X-CoinPayments-Timestamp", stamp)
		secret := "fixture-secret"
		if wantError {
			secret = "not-the-right-key"
		}
		h.Set("X-CoinPayments-Signature", coinPaymentsSignature(http.MethodPost, p.WebhookURL, cpFixtureClient, stamp, secret, body))
		err := c.Webhook(ctx, p.ID, h, body)
		if (err != nil) != wantError {
			t.Fatalf("callback %s: %v", label, err)
		}
	}
	callback("InvoiceCompleted", true)
	callback("InvoiceCompleted", false)
	callback("InvoicePaid", false)
	callback("InvoiceCompleted", false)
	var wakes int
	must(db.QueryRowContext(ctx, `SELECT count(*) FROM crypto_recharge_merchant_wakes`).Scan(&wakes))
	if wakes != 2 || payoutReads != 0 {
		t.Fatalf("callback directly changed funds work: wakes=%d payout=%d", wakes, payoutReads)
	}
	remoteStatus = "Paid"
	must(c.processMerchant(ctx, s.store, m))
	m, err = c.merchantByID(ctx, id)
	must(err)
	if m.Status != StatusConfirming || payoutReads != 0 {
		t.Fatalf("Paid is not merchant credit: %+v", m)
	}
	remoteStatus = "Completed"
	must(c.processMerchant(ctx, s.store, m))
	m, err = c.merchantByID(ctx, id)
	must(err)
	if m.Status != StatusCompleted || payoutReads != 1 {
		t.Fatalf("completed: %+v", m)
	}
	must(c.flushCredits(ctx))
	_, err = db.ExecContext(ctx, `UPDATE crypto_recharge_credit_outbox SET next_try=now()`)
	must(err)
	must(c.flushCredits(ctx))
	must(c.flushCredits(ctx))
	var balance string
	must(db.QueryRowContext(ctx, `SELECT balance::text FROM users WHERE id=1`).Scan(&balance))
	if balance != "50.00000000" || invalidateCalls != 2 {
		t.Fatalf("balance=%s invalidation calls=%d", balance, invalidateCalls)
	}
}
