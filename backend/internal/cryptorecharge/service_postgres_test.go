package cryptorecharge

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestCryptoPostgresSharedMarketRefresh(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db := cryptoTestDB(t, ctx)
	clock := time.Now().UTC().Truncate(time.Second)
	var reads atomic.Int32
	var stale atomic.Bool
	transport := providerTestTransport(func(*http.Request) (*http.Response, error) {
		reads.Add(1)
		updated := clock
		if stale.Load() {
			updated = clock.Add(-4 * time.Minute)
		}
		return providerTestResponse(http.StatusOK,
			fmt.Sprintf(`{"tether":{"cny":6.65104179297,"last_updated_at":%d}}`, updated.Unix())), nil
	})
	var replicas [2]*Service
	for i := range replicas {
		s := NewService(db, Options{Enabled: true, AcceptingOrders: true, Addresses: cpFixtureAddress, PilotUserIDs: "1",
			OKXAPIKey: "fixture", OKXSecret: "fixture", OKXPassphrase: "fixture"}, func(_ context.Context, base int64) (PricingTerms, error) {
			return PricingTerms{PayableCents: base, CreditCents: base}, nil
		}, nil, nil)
		if err := s.store.saveGate(ctx, s.poolHash, 1_000_000); err != nil {
			t.Fatal(err)
		}
		s.sources.client.Transport = transport
		s.sources.now = func() time.Time { return clock }
		replicas[i] = s
	}

	const requests = 16
	start := make(chan struct{})
	errs := make(chan error, requests)
	var wg sync.WaitGroup
	for i := 0; i < requests; i++ {
		wg.Add(1)
		go func(s *Service) {
			defer wg.Done()
			<-start
			_, err := s.Availability(ctx, 1)
			errs <- err
		}(replicas[i%len(replicas)])
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if got := reads.Load(); got != 1 {
		t.Fatalf("concurrent availability requests across replicas triggered %d upstream reads, want 1", got)
	}
	for _, s := range replicas {
		q, err := s.Quote(ctx, 1, "50.00", "")
		if err != nil || q.PayUSDT != "7.52" || q.Rate != "6.65104179297" || !q.RateUpdatedAt.Equal(clock) {
			t.Fatalf("want same published quote across replicas, got %+v, %v", q, err)
		}
	}

	if _, err := db.ExecContext(ctx, `UPDATE crypto_recharge_runtime SET rate_requested_at=clock_timestamp()-interval '65 seconds' WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	stale.Store(true)
	if err := replicas[0].refreshRate(ctx); !errors.Is(err, ErrRateUnavailable) {
		t.Fatalf("expected stale source response to be rejected, got %v", err)
	}
	if err := replicas[1].refreshRate(ctx); err != nil || reads.Load() != 2 {
		t.Fatalf("failed refresh must also be throttled, got reads=%d, err=%v", reads.Load(), err)
	}
	q, err := replicas[1].Quote(ctx, 1, "50.00", "")
	if err != nil || !q.RateUpdatedAt.Equal(clock) {
		t.Fatalf("failed refresh overwrote fresh cached quote: %+v, %v", q, err)
	}
}

func TestCryptoPostgresSwitchStopsNewOrdersButDrainsAssignedOrders(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db := cryptoTestDB(t, ctx)
	clock := time.Now().UTC().Truncate(time.Second)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	setSwitch := func(value string) {
		_, err := db.ExecContext(ctx, `INSERT INTO settings (key,value) VALUES ('crypto_recharge_enabled',$1)
			ON CONFLICT (key) DO UPDATE SET value=excluded.value`, value)
		must(err)
	}
	_, err := db.ExecContext(ctx, `INSERT INTO users (id) VALUES (1),(2)`)
	must(err)
	const address = "T9yD14Nj9j7xAB4dbGeiX9h8unkKHxuWwb" // synthetic fixture; transport never sends a real request
	price := func(_ context.Context, base int64) (PricingTerms, error) {
		return PricingTerms{PayableCents: base, CreditCents: base}, nil
	}
	preview := NewService(db, Options{}, price, nil, nil)
	pilot := NewService(db, Options{AcceptingOrders: true, Addresses: address, PilotUserIDs: "1,2",
		OKXAPIKey: "fixture-key", OKXSecret: "fixture-secret", OKXPassphrase: "fixture-passphrase"}, price, nil, nil)
	var receipt string
	marketReads, okxReads := 0, 0
	transport := providerTestTransport(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/api/v3/simple/price":
			marketReads++
			return providerTestResponse(200, fmt.Sprintf(`{"tether":{"cny":6.65,"last_updated_at":%d}}`, clock.Unix())), nil
		case "/api/v5/asset/deposit-history":
			okxReads++
			return providerTestResponse(200, fmt.Sprintf(`{"code":"0","data":[%s]}`, receipt)), nil
		default:
			return nil, fmt.Errorf("unexpected upstream path %s", r.URL.Path)
		}
	})
	preview.sources.client.Transport = transport
	pilot.sources.client.Transport = transport
	if _, err := preview.Availability(ctx, 1); !errors.Is(err, ErrDisabled) {
		t.Fatalf("default gate: %v", err)
	}
	must(pilot.reconcile(ctx))
	if okxReads != 0 || marketReads != 0 {
		t.Fatal("disabled feature with no orders contacted a provider")
	}

	setSwitch("true")
	availability, err := preview.Availability(ctx, 1)
	must(err)
	if availability.Rate != "" || availability.AcceptingOrders || availability.Reason != "paused" || marketReads != 0 {
		t.Fatalf("opening the entry alone must not request a quote: %+v", availability)
	}
	must(pilot.store.saveGate(ctx, pilot.poolHash, 1_000_000))
	availability, err = pilot.Availability(ctx, 1)
	must(err)
	if !availability.AcceptingOrders || availability.Rate != "6.65" || marketReads != 1 {
		t.Fatalf("eligible checkout should refresh its quote: %+v", availability)
	}
	q, err := pilot.Quote(ctx, 1, "50.00", "")
	must(err)
	if _, err := preview.CreateOrder(ctx, 1, "50.00", uuid.NewString(), q.ID, ""); !errors.Is(err, ErrNotReady) {
		t.Fatalf("preview accepted an order: %v", err)
	}
	// Close after the preflight read (while pricing) but before the order
	// transaction. The write itself must recheck the persisted setting.
	pilot.price = func(ctx context.Context, base int64) (PricingTerms, error) {
		setSwitch("false")
		return price(ctx, base)
	}
	if _, err := pilot.CreateOrder(ctx, 1, "50.00", uuid.NewString(), q.ID, ""); !errors.Is(err, ErrDisabled) {
		t.Fatalf("in-flight checkout ignored the closed switch: %v", err)
	}
	pilot.price = price
	setSwitch("true")
	request := uuid.NewString()
	order, err := pilot.CreateOrder(ctx, 1, "50.00", request, q.ID, "")
	must(err)
	q2, err := pilot.Quote(ctx, 2, "50.00", "")
	must(err)

	// Simulate two replicas sharing the same saved setting. An old quote and
	// even a still-valid OKX readiness record must not permit a new order.
	setSwitch("false")
	if _, err := preview.Availability(ctx, 1); !errors.Is(err, ErrDisabled) {
		t.Fatalf("availability stayed enabled: %v", err)
	}
	if _, err := pilot.Quote(ctx, 2, "50.00", ""); !errors.Is(err, ErrDisabled) {
		t.Fatalf("quotes stayed enabled: %v", err)
	}
	if _, err := pilot.CreateOrder(ctx, 2, "50.00", uuid.NewString(), q2.ID, ""); !errors.Is(err, ErrDisabled) {
		t.Fatalf("new order not stopped: %v", err)
	}
	if retried, err := pilot.CreateOrder(ctx, 1, "50.00", request, q.ID, ""); err != nil || retried.ID != order.ID {
		t.Fatalf("existing idempotent request should still read the original order: %+v, %v", retried, err)
	}
	if _, err := pilot.Order(ctx, 2, order.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("wrong owner read private order: %v", err)
	}

	receipt = fmt.Sprintf(`{"ccy":"USDT","chain":"USDT-TRC20","to":%q,"depId":"fixture-receipt","txId":%q,"amt":%q,"ts":"%d","state":"2"}`,
		address, "ba0f2308967f7eb07f6f2e5ea6b36c32cab181f82578d42af01f30bca72eefb7", order.PayUSDT, order.CreatedAt.Add(time.Millisecond).UnixMilli())
	must(pilot.reconcile(ctx))
	history, err := pilot.Orders(ctx, 1)
	must(err)
	if len(history) != 1 || history[0].Status != StatusCompleted || okxReads != 1 {
		t.Fatalf("existing receipt not reconciled while closed: %+v, history reads=%d", history, okxReads)
	}
	var balance string
	must(db.QueryRowContext(ctx, `SELECT balance::text FROM users WHERE id=1`).Scan(&balance))
	if balance != "50.00000000" {
		t.Fatalf("existing order balance: %s", balance)
	}
}
