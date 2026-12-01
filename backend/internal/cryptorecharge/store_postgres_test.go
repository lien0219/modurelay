package cryptorecharge

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func cryptoTestDB(t *testing.T, ctx context.Context, beforeNetworks ...bool) *sql.DB {
	t.Helper()
	raw := os.Getenv("CRYPTO_RECHARGE_TEST_DSN")
	if raw == "" {
		t.Skip("CRYPTO_RECHARGE_TEST_DSN is required for the isolated PostgreSQL test")
	}
	dsn, err := url.Parse(raw)
	if err != nil || dsn.Scheme != "postgres" || dsn.Path != "/crypto_recharge_test" {
		t.Fatal("test requires a URL for the dedicated crypto_recharge_test database")
	}
	schema := "crypto_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	owner, err := sql.Open("postgres", dsn.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = owner.Close() })
	if _, err := owner.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := owner.ExecContext(cleanup, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	query := dsn.Query()
	query.Set("search_path", schema)
	dsn.RawQuery = query.Encode()
	db, err := sql.Open("postgres", dsn.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.ExecContext(ctx, `CREATE TABLE users (
        id BIGINT PRIMARY KEY, email TEXT NOT NULL DEFAULT '', status TEXT NOT NULL DEFAULT 'active', deleted_at TIMESTAMPTZ,
        balance NUMERIC(20,8) NOT NULL DEFAULT 0 CHECK (balance < 1000),
        total_recharged NUMERIC(20,8) NOT NULL DEFAULT 0, updated_at TIMESTAMPTZ NOT NULL DEFAULT now());
        CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT NOT NULL, updated_at TIMESTAMPTZ NOT NULL DEFAULT now())`); err != nil {
		t.Fatal(err)
	}
	files := []string{"299_crypto_recharge.sql", "300_crypto_recharge_setting.sql", "301_crypto_recharge_merchant.sql"}
	if len(beforeNetworks) == 0 || !beforeNetworks[0] {
		files = append(files, "302_crypto_recharge_networks_history.sql", "303_chain_recharge_balance_gate.sql", "304_crypto_recharge_okx_scan_progress.sql", "305_crypto_recharge_okx_scan_catchup.sql")
	}
	for _, file := range files {
		migration, err := migrations.FS.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, string(migration)); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func TestCryptoPostgresAddressReservationAndSettlement(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	db := cryptoTestDB(t, ctx)
	repo := store{db: db, enabledByConfig: true}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := db.ExecContext(ctx, `INSERT INTO users (id,total_recharged) VALUES (1,7),(2,7),(3,7),(4,7),(5,7)`)
	must(err)
	const poolHash = "verified addresses"
	pool := []string{"test-address-a", "test-address-b", "test-address-c", "test-address-d", "test-address-e"}
	clock := time.Now().UTC().Truncate(time.Second)
	rate := marketRate{Rate: decimal.RequireFromString("6.65104179297"), UpdatedAt: clock}
	terms := PricingTerms{PayableCents: 5000, CreditCents: 5000}
	must(repo.saveRate(ctx, rate))
	must(repo.saveGate(ctx, poolHash, 1_000_000))
	quote := func(id int64) Quote {
		q, err := makeQuote(id, 5000, terms, rate, 1_000_000, clock)
		must(err)
		return q
	}
	issue := func(id int64, request uuid.UUID) Order {
		order, err := repo.create(ctx, id, request, quote(id).ID, 5000, terms, pool, poolHash)
		must(err)
		return order
	}
	q1, q2 := quote(1), quote(2)
	ids := []uuid.UUID{uuid.New(), uuid.New()}
	orders := make([]Order, 2)
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i, q := range []Quote{q1, q2} {
		wg.Add(1)
		go func(i int, q Quote) {
			defer wg.Done()
			orders[i], errs[i] = repo.create(ctx, int64(i+1), ids[i], q.ID, 5000, terms, pool, poolHash)
		}(i, q)
	}
	wg.Wait()
	must(errs[0])
	must(errs[1])
	a, b := orders[0], orders[1]
	if a.Address == b.Address || a.PayUSDT != "7.52" || b.PayUSDT != a.PayUSDT {
		t.Fatalf("wrong reservation: %+v %+v", a, b)
	}
	if retry := issue(1, ids[0]); retry.ID != a.ID {
		t.Fatal("retry created a new order")
	}
	if _, err := repo.create(ctx, 1, uuid.New(), q1.ID, 5000, terms, pool, poolHash); !errors.Is(err, ErrActiveOrder) {
		t.Fatalf("second active order: %v", err)
	}
	if _, err := repo.userOrder(ctx, 2, uuid.MustParse(a.ID)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("wrong order owner: %v", err)
	}
	if _, err := repo.create(ctx, 3, uuid.New(), q1.ID, 5000, terms, pool, poolHash); !errors.Is(err, ErrQuoteChanged) {
		t.Fatalf("foreign quote: %v", err)
	}

	receipt := func(order Order, id, state string) deposit {
		return deposit{ID: id, Address: order.Address, Units: order.PayUnits, TxID: strings.Repeat("a", 64), Time: order.CreatedAt.Add(time.Second).Truncate(time.Millisecond), State: state}
	}
	d1, d2 := receipt(a, "receipt1", "1"), receipt(b, "receipt2", "2")
	must(repo.recordDeposits(ctx, []deposit{d1, d2}))
	pending, err := repo.candidates(ctx)
	must(err)
	if len(pending) != 2 {
		t.Fatalf("expected 2 candidates, got %d", len(pending))
	}
	apply := func(order Order, user int64, want bool) {
		credited, err := repo.settle(ctx, settlementCandidate{orderID: order.ID, userID: user})
		must(err)
		if credited != want {
			t.Fatalf("unexpected credit for %d: %v", user, credited)
		}
	}
	balance := func(user int64, want string) {
		var available, total string
		must(db.QueryRowContext(ctx, `SELECT balance::text,total_recharged::text FROM users WHERE id=$1`, user).Scan(&available, &total))
		if available != want {
			t.Fatalf("user %d: balance=%s want %s", user, available, want)
		}
		if total != "7.00000000" {
			t.Errorf("user %d: legacy total_recharged was changed to %s", user, total)
		}
	}
	apply(a, 1, false)
	balance(1, "0.00000000")
	apply(b, 2, true)
	must(repo.recordDeposits(ctx, []deposit{d2}))
	apply(b, 2, false)
	balance(2, "50.00000000")
	d1.State = "2"
	must(repo.recordDeposits(ctx, []deposit{d1}))
	concurrent := make(chan struct {
		credited bool
		err      error
	}, 2)
	for range 2 {
		go func() {
			credited, err := repo.settle(ctx, settlementCandidate{orderID: a.ID, userID: 1})
			concurrent <- struct {
				credited bool
				err      error
			}{credited, err}
		}()
	}
	creditedCount := 0
	for range 2 {
		result := <-concurrent
		must(result.err)
		if result.credited {
			creditedCount++
		}
	}
	if creditedCount != 1 {
		t.Fatalf("concurrent credit count %d", creditedCount)
	}
	balance(1, "50.00000000")

	// A failed balance write must roll back the order state and receipt claim.
	c := issue(3, uuid.New())
	_, err = db.ExecContext(ctx, `UPDATE users SET balance=990 WHERE id=3`)
	must(err)
	d3 := receipt(c, "receipt3", "2")
	must(repo.recordDeposits(ctx, []deposit{d3}))
	if credited, err := repo.settle(ctx, settlementCandidate{orderID: c.ID, userID: 3}); err == nil || credited {
		t.Fatalf("failed credit was not rolled back: %v, %v", credited, err)
	}
	after, err := repo.userOrder(ctx, 3, uuid.MustParse(c.ID))
	must(err)
	if after.Status != StatusPending || after.CompletedAt != nil {
		t.Fatalf("uncommitted credit changed order %+v", after)
	}
	_, err = db.ExecContext(ctx, `UPDATE users SET balance=0 WHERE id=3`)
	must(err)
	apply(c, 3, true)
	balance(3, "50.00000000")

	d := issue(4, uuid.New())
	late := receipt(d, "receipt4", "2")
	late.Time = d.ExpiresAt.Add(time.Second).Truncate(time.Millisecond)
	must(repo.recordDeposits(ctx, []deposit{late}))
	apply(d, 4, false)
	after, err = repo.userOrder(ctx, 4, uuid.MustParse(d.ID))
	must(err)
	if after.Status != StatusReview || after.ReviewReason != "outside_order_window" {
		t.Fatalf("late transfer: %+v", after)
	}
	balance(4, "0.00000000")
	// The late receipt stays quarantined on its original address but must
	// not block a different order from the same user on an unused address.
	next := issue(4, uuid.New())
	if next.Address == d.Address || next.Status != StatusPending {
		t.Fatalf("late address was reissued: %+v", next)
	}
	if _, err := repo.create(ctx, 5, uuid.New(), quote(5).ID, 5000, terms, pool, poolHash); !errors.Is(err, ErrAddressesFull) {
		t.Fatalf("reused address: %v", err)
	}
}
