package cryptorecharge

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func merchantReconcileFixture(t *testing.T, status string) (*Service, *sql.DB, uuid.UUID, uuid.UUID, cpInvoice) {
	t.Helper()
	ctx := t.Context()
	db := cryptoTestDB(t, ctx)
	if _, err := db.ExecContext(ctx, `INSERT INTO users(id,email) VALUES (1,'payer@example.net'),(2,'second@example.net');
		UPDATE settings SET value='true' WHERE key='crypto_recharge_enabled'`); err != nil {
		t.Fatal(err)
	}
	s := NewService(db, Options{}, func(_ context.Context, base int64) (PricingTerms, error) {
		return PricingTerms{base, base}, nil
	}, nil, nil)
	s.AttachControl(bytes.Repeat([]byte{0x43}, 32), nil)
	p, err := s.Control().SaveProfile(ctx, 1, ProfileInput{Provider: ProviderCoinPayments, Name: "Fixture store", Region: "a", ClientID: cpFixtureClient,
		ClientSecret: "fixture-secret", MinCNY: "1", MaxCNY: "100", DailyCNY: "200", PilotUserIDs: []int64{1, 2}})
	if err != nil {
		t.Fatal(err)
	}
	id, created := uuid.New(), time.Now().UTC().Truncate(time.Second).Add(-72*time.Hour)
	invoice := cpInvoice{ID: cpFixtureInvoice, PO: id.String(), Integration: cpFixtureClient, Created: created, PaymentExpiry: created.Add(time.Hour),
		Currency: cpCurrency{ID: cpCNY}, Amount: cpInvoiceAmount{Total: "50.00"},
		Payments: []cpPayment{{CurrencyID: cpTRC20, Address: cpFixtureAddress, Expected: "7.52", Actual: "0"}}}
	if _, err = db.ExecContext(ctx, `INSERT INTO crypto_recharge_merchant_orders
		(id,user_id,request_id,quote_id,profile_id,invoice_id,amount_cny_cents,payable_cny_cents,credit_cents,pay_units,estimate_units,rate,rate_updated_at,address,status,created_at,expires_at,submitted_at,next_check)
		VALUES($1,1,$2,'fixture',$3,$4,5000,5000,5000,7520000,7520000,6.65,$5,$6,$7,$5,$8,$5,now())`,
		id, uuid.New(), p.ID, cpFixtureInvoice, created, cpFixtureAddress, status, invoice.PaymentExpiry); err != nil {
		t.Fatal(err)
	}
	return s, db, p.ID, id, invoice
}

func TestMissingOldMerchantPayoutDoesNotKeepMerchantClosed(t *testing.T) {
	ctx := t.Context()
	s, db, profileID, id, invoice := merchantReconcileFixture(t, StatusConfirming)
	c := s.Control()
	invoice.Status, invoice.Payments[0].Actual = "Completed", "7.52"
	payoutStatus, merchantStatus := http.StatusNotFound, http.StatusOK
	lookups := 0
	c.http.Transport = providerTestTransport(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Path {
		case "/api/v1/merchant/currencies":
			return providerTestResponse(merchantStatus, fmt.Sprintf(`{"items":[{"currency":{"id":%q,"status":"active","decimalPlaces":6,"capabilities":["payments"]},"switcherStatus":"enabled"}]}`, cpTRC20)), nil
		case cpInvoices:
			return providerTestResponse(merchantStatus, `{"items":[]}`), nil
		case cpInvoices + "/" + cpFixtureInvoice:
			body, err := json.Marshal(invoice)
			return providerTestResponse(200, string(body)), err
		case cpInvoices + "/" + cpFixtureInvoice + "/payouts":
			lookups++
			return providerTestResponse(payoutStatus, `{}`), nil
		default:
			return nil, fmt.Errorf("unexpected fixture path %s", req.URL.Path)
		}
	})
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(c.VerifyProfile(ctx, 1, profileID))
	must(c.SetAdmission(ctx, 1, profileID, admissionPilot))
	must(s.store.saveRate(ctx, marketRate{decimal.RequireFromString("6.65"), time.Now()}))
	for i, code := range []int{404, 404, 401, 404, 404, 404} {
		payoutStatus = code
		_, err := db.ExecContext(ctx, `UPDATE crypto_recharge_merchant_orders SET next_check=clock_timestamp() WHERE id=$1 AND next_check IS NOT NULL`, id)
		must(err)
		active, mode, err := c.active(ctx)
		must(err)
		must(c.reconcileMerchant(ctx, s, active, mode))
		if i < 5 {
			if err := c.VerifyProfile(ctx, 1, profileID); !errors.Is(err, ErrVerificationRequired) {
				t.Fatalf("attempt %d (%d): the incident cleared prematurely: %v", i+1, code, err)
			}
		}
	}
	row, err := c.merchantByID(ctx, id)
	must(err)
	var queued bool
	var balance string
	must(db.QueryRowContext(ctx, `SELECT next_check IS NOT NULL,(SELECT balance::text FROM users WHERE id=1)
		FROM crypto_recharge_merchant_orders WHERE id=$1`, id).Scan(&queued, &balance))
	if row.Status != StatusReview || row.ReviewReason != "settlement_evidence_missing" || row.invoice.UUID.String() != cpFixtureInvoice || row.Address != cpFixtureAddress || queued || lookups != 6 || balance != "0.00000000" {
		t.Fatalf("missing payout must retain evidence in uncredited review: status=%s reason=%s queued=%t lookups=%d balance=%s", row.Status, row.ReviewReason, queued, lookups, balance)
	}
	merchantStatus = http.StatusUnauthorized
	if err := c.VerifyProfile(ctx, 1, profileID); !errors.Is(err, ErrVerificationRequired) {
		t.Fatalf("an actual merchant failure must still close checkout: %v", err)
	}
	merchantStatus = http.StatusOK
	must(c.VerifyProfile(ctx, 1, profileID))
	quote, err := s.Quote(ctx, 2, "50", tronNetwork)
	must(err)
	order, err := s.CreateOrder(ctx, 2, "50", uuid.NewString(), quote.ID, tronNetwork)
	if err != nil || order.Status != StatusPreparing {
		t.Fatalf("a healthy merchant must accept another user's order: %+v, %v", order, err)
	}
}

func TestExpiredUnpaidMerchantInvoiceLeavesPollingQueue(t *testing.T) {
	ctx := t.Context()
	s, db, _, id, invoice := merchantReconcileFixture(t, StatusExpired)
	c := s.Control()
	invoice.Status = "Unpaid"
	c.http.Transport = providerTestTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path != cpInvoices+"/"+cpFixtureInvoice {
			return nil, fmt.Errorf("unexpected fixture path %s", req.URL.Path)
		}
		body, err := json.Marshal(invoice)
		return providerTestResponse(200, string(body)), err
	})
	read := func() (status string, queued bool) {
		t.Helper()
		if err := db.QueryRowContext(ctx, `SELECT status,next_check IS NOT NULL FROM crypto_recharge_merchant_orders WHERE id=$1`, id).Scan(&status, &queued); err != nil {
			t.Fatal(err)
		}
		return
	}
	processAt := func(now time.Time) {
		t.Helper()
		c.now = func() time.Time { return now }
		m, err := c.merchantByID(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if err := c.processMerchant(ctx, s.store, m); err != nil {
			t.Fatal(err)
		}
	}
	processAt(invoice.PaymentExpiry.Add(23 * time.Hour))
	if status, queued := read(); status != StatusExpired || !queued {
		t.Fatalf("must watch for a late payment inside the grace period: %s queued=%t", status, queued)
	}
	processAt(invoice.PaymentExpiry.Add(24 * time.Hour))
	if status, queued := read(); status != StatusExpired || queued {
		t.Fatalf("expired unpaid invoice must leave polling: %s queued=%t", status, queued)
	}
	if err := c.ScheduleReconcile(ctx, 1, id); err != nil {
		t.Fatal(err)
	}
	if _, queued := read(); !queued {
		t.Fatal("administrator can no longer schedule a lookup")
	}
	invoice.Payments[0].Actual = "1.00"
	processAt(invoice.PaymentExpiry.Add(24*time.Hour + time.Second))
	if status, queued := read(); status != StatusReview || queued {
		t.Fatalf("payment seen on recheck must be held for review: %s queued=%t", status, queued)
	}
}

func okxReconcileFixture(t *testing.T, now *time.Time, history *[]historyItem, cursors *[]string) *Service {
	t.Helper()
	s := NewService(nil, Options{OKXAPIKey: "fixture", OKXSecret: "fixture", OKXPassphrase: "fixture"}, nil, nil, nil)
	s.sources.now, s.sources.pagePause = func() time.Time { return *now }, 0
	s.sources.client.Transport = providerTestTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path != "/api/v5/asset/deposit-history" {
			return nil, fmt.Errorf("unexpected fixture path %s", req.URL.Path)
		}
		cursor := req.URL.Query().Get("after")
		*cursors = append(*cursors, cursor)
		before := int64(0)
		if cursor != "" {
			var err error
			before, err = strconv.ParseInt(cursor, 10, 64)
			if err != nil {
				return nil, err
			}
		}
		page := make([]historyItem, 0, historyPageSize)
		for _, item := range *history {
			ts, err := strconv.ParseInt(item.Timestamp, 10, 64)
			if err != nil {
				return nil, err
			}
			if before == 0 || ts < before {
				page = append(page, item)
			}
			if len(page) == historyPageSize {
				break
			}
		}
		body, err := json.Marshal(map[string]any{"code": "0", "data": page})
		return providerTestResponse(200, string(body)), err
	})
	return s
}

func insertOKXReconcileOrder(t *testing.T, db *sql.DB, user int64, address string, created time.Time, completed bool) uuid.UUID {
	t.Helper()
	ctx := t.Context()
	if _, err := db.ExecContext(ctx, `INSERT INTO users(id) VALUES($1)`, user); err != nil {
		t.Fatal(err)
	}
	id := uuid.New()
	if _, err := db.ExecContext(ctx, `INSERT INTO crypto_recharge_orders
		(id,user_id,request_id,quote_id,amount_cny_cents,payable_cny_cents,credit_cents,pay_units,rate,rate_updated_at,address,status,created_at,expires_at)
		VALUES($1,$2,$3,'fixture',5000,5000,5000,7520000,6.65,$4,$5,'pending',$4,$6)`,
		id, user, uuid.New(), created, address, created.Add(15*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if completed {
		if _, err := db.ExecContext(ctx, `INSERT INTO crypto_recharge_deposits(deposit_id,address,tx_id,amount_units,provider_state,received_at)
			VALUES('fixture-settled',$1,$2,7520000,'2',$3)`, address, strings.Repeat("d", 64), created.Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, `UPDATE crypto_recharge_orders SET status='completed',paid_deposit_id='fixture-settled',completed_at=$2 WHERE id=$1`,
			id, created.Add(2*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	return id
}

func okxFixtureDeposit(id, address, state, hexDigit string, received time.Time) historyItem {
	return historyItem{Asset: Asset, Chain: Network, Address: address, Amount: "7.52", ID: id,
		TxID: strings.Repeat(hexDigit, 64), Timestamp: strconv.FormatInt(received.UnixMilli(), 10), State: state}
}

func okxHistoryBacklog(now time.Time) []historyItem {
	history := make([]historyItem, maxHistoryPages*historyPageSize)
	for i := range history {
		history[i].Timestamp = strconv.FormatInt(now.Add(-30*time.Minute-time.Duration(i)*time.Second).UnixMilli(), 10)
	}
	return history
}

func TestOKXCompletedOrderDoesNotBlockRecentDeposit(t *testing.T) {
	ctx := t.Context()
	db := cryptoTestDB(t, ctx)
	now := time.Now().UTC().Truncate(time.Millisecond)
	oldAddress := "fixture-old-address"
	oldOrder := insertOKXReconcileOrder(t, db, 1, oldAddress, now.Add(-72*time.Hour), true)
	newOrder := insertOKXReconcileOrder(t, db, 2, cpFixtureAddress, now.Add(-5*time.Minute), false)
	history := append([]historyItem{
		okxFixtureDeposit("new-receipt", cpFixtureAddress, "2", "a", now.Add(-time.Minute)),
		okxFixtureDeposit("duplicate-late", oldAddress, "2", "b", now.Add(-2*time.Minute)),
	}, okxHistoryBacklog(now)...)
	var cursors []string
	s := okxReconcileFixture(t, &now, &history, &cursors)
	s.store.db = db
	if err := s.reconcile(ctx); err != nil {
		t.Fatalf("reconcile with a completed old order: pages=%d: %v", len(cursors), err)
	}
	old, err := s.Order(ctx, 1, oldOrder.String())
	if err != nil || old.Status != StatusCompleted || old.ReviewReason != "additional_receipt" {
		t.Fatalf("late duplicate evidence was lost: %+v, %v", old, err)
	}
	order, err := s.Order(ctx, 2, newOrder.String())
	if err != nil || order.Status != StatusCompleted || len(cursors) != 1 {
		t.Fatalf("new deposit stuck behind completed old order: status=%s pages=%d err=%v", order.Status, len(cursors), err)
	}
}

func TestOKXResumesHistoryAndRefreshesOldPendingReceipt(t *testing.T) {
	t.Run("page budget exhausted", func(t *testing.T) { testOKXResumesHistory(t, false) })
	t.Run("upstream interrupted", func(t *testing.T) { testOKXResumesHistory(t, true) })
}

func testOKXResumesHistory(t *testing.T, interrupted bool) {
	t.Helper()
	ctx := t.Context()
	db := cryptoTestDB(t, ctx)
	now := time.Now().UTC().Truncate(time.Millisecond)
	oldCreated, oldAddress := now.Add(-72*time.Hour), "fixture-old-address"
	oldOrder := insertOKXReconcileOrder(t, db, 1, oldAddress, oldCreated, false)
	newOrder := insertOKXReconcileOrder(t, db, 2, cpFixtureAddress, now.Add(-5*time.Minute), false)
	pending := okxFixtureDeposit("old-pending", oldAddress, "1", "a", oldCreated.Add(time.Minute))
	history := append([]historyItem{okxFixtureDeposit("new-receipt", cpFixtureAddress, "2", "b", now.Add(-time.Minute))}, okxHistoryBacklog(now)...)
	history = append(history, pending)
	var cursors []string
	s := okxReconcileFixture(t, &now, &history, &cursors)
	s.store.db = db
	firstPages, wantErr := maxHistoryPages, errOKXHistoryPending
	if interrupted {
		firstPages, wantErr = 1, errProviderNetwork
		transport := s.sources.client.Transport
		s.sources.client.Transport = providerTestTransport(func(req *http.Request) (*http.Response, error) {
			if len(cursors) == 1 {
				return providerTestResponse(503, `{}`), nil
			}
			return transport.RoundTrip(req)
		})
	}
	if err := s.reconcile(ctx); !errors.Is(err, wantErr) {
		t.Fatalf("first batch must remain incomplete: %v", err)
	}
	var saved, credited bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM crypto_recharge_deposits WHERE deposit_id='new-receipt'),
		(SELECT status='completed' FROM crypto_recharge_orders WHERE id=$1)`, newOrder).Scan(&saved, &credited); err != nil {
		t.Fatal(err)
	}
	if !saved || credited || len(cursors) != firstPages {
		t.Fatalf("partial scan must preserve its receipt without a credit: saved=%t credited=%t pages=%d", saved, credited, len(cursors))
	}
	cursors = nil
	s = okxReconcileFixture(t, &now, &history, &cursors)
	s.store.db = db
	if err := s.reconcile(ctx); !errors.Is(err, errOKXHistoryPending) {
		t.Fatalf("finishing the tail must require a fresh head scan: %v", err)
	}
	if len(cursors) == 0 || cursors[0] == "" {
		t.Fatalf("worker restart lost its history cursor: %v", cursors)
	}
	order, err := s.Order(ctx, 2, newOrder.String())
	if err != nil || order.Status == StatusCompleted {
		t.Fatalf("must scan recent history again before settling after a backfill: %+v, %v", order, err)
	}
	cursors = nil
	if err := s.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	order, err = s.Order(ctx, 2, newOrder.String())
	if err != nil || order.Status != StatusCompleted {
		t.Fatalf("fresh scan did not settle the new receipt: %+v, %v", order, err)
	}
	order, err = s.Order(ctx, 1, oldOrder.String())
	if err != nil || order.Status != StatusConfirming {
		t.Fatalf("historical pending receipt should await confirmation: %+v, %v", order, err)
	}
	now = now.Add(30 * time.Minute)
	pending.State = "2"
	history[len(history)-1] = pending
	cursors = nil
	if err := s.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	order, err = s.Order(ctx, 1, oldOrder.String())
	if err != nil || order.Status != StatusCompleted || len(cursors) > 4 {
		t.Fatalf("old confirmation should settle without replaying account history: status=%s pages=%d err=%v", order.Status, len(cursors), err)
	}
	if err := s.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	var balance string
	if err := db.QueryRowContext(ctx, `SELECT sum(balance)::text FROM users`).Scan(&balance); err != nil || balance != "100.00000000" {
		t.Fatalf("expected exactly two credits after retries, balance=%s err=%v", balance, err)
	}
}

func TestOKXDenseOverlapSettlesAfterBackfillAndHeadCatchup(t *testing.T) {
	ctx := t.Context()
	db := cryptoTestDB(t, ctx)
	now := time.Now().UTC().Truncate(time.Millisecond)
	orderID := insertOKXReconcileOrder(t, db, 1, cpFixtureAddress, now.Add(-5*time.Minute), false)
	otherAddress := "fixture-dense-other"
	otherID := insertOKXReconcileOrder(t, db, 2, otherAddress, now.Add(-5*time.Minute), false)
	lateAddress := "fixture-dense-late"
	lateID := insertOKXReconcileOrder(t, db, 3, lateAddress, now.Add(-5*time.Minute), false)
	history := []historyItem{
		okxFixtureDeposit("dense-receipt", cpFixtureAddress, "2", "b", now.Add(-time.Minute)),
		okxFixtureDeposit("other-initial", otherAddress, "2", "c", now.Add(-90*time.Second)),
	}
	// More than one cycle's page budget, entirely inside the usual overlap.
	for i := 0; i < maxHistoryPages*historyPageSize+50; i++ {
		stamp := now.Add(-2*time.Minute - time.Duration(i)*200*time.Millisecond)
		history = append(history, historyItem{Timestamp: strconv.FormatInt(stamp.UnixMilli(), 10)})
	}
	var cursors []string
	for cycle := 0; cycle < 2; cycle++ {
		s := okxReconcileFixture(t, &now, &history, &cursors)
		s.store.db = db
		if err := s.reconcile(ctx); !errors.Is(err, errOKXHistoryPending) {
			t.Fatalf("cycle %d must finish coverage before settling: %v", cycle+1, err)
		}
		order, err := s.Order(ctx, 1, orderID.String())
		if err != nil || order.Status == StatusCompleted {
			t.Fatalf("cycle %d settled before covering the latest history: %+v, %v", cycle+1, order, err)
		}
	}
	// A deposit becomes visible later with a timestamp just before the
	// saved frontier. A catch-up must still keep it if it sees it.
	history = append([]historyItem{okxFixtureDeposit("other-duplicate", otherAddress, "2", "d", now.Add(-time.Second))}, history...)
	// An older valid receipt is only visible on a later page. If the
	// worker was delayed past the overlap, preserve that rescan window.
	late := okxFixtureDeposit("late-visible", lateAddress, "2", "e", now.Add(-3*time.Minute+100*time.Millisecond))
	history = append(history, late)
	slices.SortFunc(history, func(a, b historyItem) int { return strings.Compare(b.Timestamp, a.Timestamp) })
	now = now.Add(20 * time.Minute)
	cursors = nil
	s := okxReconcileFixture(t, &now, &history, &cursors)
	s.store.db = db
	if err := s.reconcile(ctx); err != nil {
		t.Fatalf("fresh scan repeated the already covered overlap: pages=%d err=%v", len(cursors), err)
	}
	order, err := s.Order(ctx, 1, orderID.String())
	if err != nil || order.Status != StatusCompleted || len(cursors) != 1 {
		t.Fatalf("fresh head did not settle the order: status=%s pages=%d err=%v", order.Status, len(cursors), err)
	}
	other, err := s.Order(ctx, 2, otherID.String())
	if err != nil || other.Status != StatusReview || other.ReviewReason != "multiple_receipts" {
		t.Fatalf("late visibility must retain both receipts for review: status=%s reason=%s err=%v", other.Status, other.ReviewReason, err)
	}
	for i := 0; i < 3; i++ {
		err := s.reconcile(ctx)
		if err != nil && !errors.Is(err, errOKXHistoryPending) {
			t.Fatal(err)
		}
	}
	lateOrder, err := s.Order(ctx, 3, lateID.String())
	if err != nil || lateOrder.Status != StatusCompleted {
		t.Fatalf("catch-up left a gap in the delayed receipt window: status=%s err=%v", lateOrder.Status, err)
	}
}
