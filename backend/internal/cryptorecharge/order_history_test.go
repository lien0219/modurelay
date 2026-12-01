package cryptorecharge

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/google/uuid"
)

func TestCryptoHistoryCoversEveryPageAndIsScoped(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	db := cryptoTestDB(t, ctx)
	s := NewService(db, Options{}, nil, nil, nil)
	c := &Control{db: db, now: time.Now, wake: make(chan struct{}, 1)}
	s.control = c
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	profile := uuid.New()
	_, err := db.ExecContext(ctx, `INSERT INTO crypto_recharge_profiles (id,provider,name,region,sealed,pilot_users,min_cents,max_cents,daily_cents)
        VALUES($1,'coinpayments','fixture','a','fixture',ARRAY[1],100,5000,5000)`, profile)
	must(err)
	newest := time.Now().UTC().Truncate(time.Second)
	for i := range 43 {
		owner := int64(1)
		if i == 42 {
			owner = 2
		}
		created := newest.Add(-time.Duration(i) * time.Hour)
		id := uuid.MustParse(fmt.Sprintf("00000000-0000-4000-8000-%012d", i+1))
		if i%2 == 0 {
			_, err = db.ExecContext(ctx, `INSERT INTO crypto_recharge_orders (id,user_id,request_id,quote_id,amount_cny_cents,payable_cny_cents,credit_cents,pay_units,rate,rate_updated_at,address,status,created_at,expires_at)
                VALUES ($1,$2,$1,'fixture',5000,5000,5000,7500000,6.67,$3,$1::uuid::text,'expired',$3,$3::timestamptz+interval '30 min')`, id, owner, created)
		} else {
			_, err = db.ExecContext(ctx, `INSERT INTO crypto_recharge_merchant_orders (id,user_id,request_id,quote_id,profile_id,amount_cny_cents,payable_cny_cents,credit_cents,estimate_units,rate,rate_updated_at,status,created_at,expires_at,network)
                VALUES ($1,$2,$1,'fixture',$4,5000,5000,5000,7500000,6.67,$3,'expired',$3,$3::timestamptz+interval '30 min','bep20')`, id, owner, created, profile)
		}
		must(err)
	}
	first, total, err := s.OrderHistory(ctx, 1, HistoryFilter{Page: 1, PageSize: 20})
	must(err)
	last, total2, err := s.OrderHistory(ctx, 1, HistoryFilter{Page: 3, PageSize: 20})
	must(err)
	if total != 42 || total2 != 42 || len(first) != 20 || len(last) != 2 || last[0].Network != tronNetwork || last[1].Network != "bep20" || last[0].Address != "" {
		t.Fatalf("unexpected scoped history: %d %d %d %d %+v", total, total2, len(first), len(last), last)
	}
	_, n, err := s.OrderHistory(ctx, 1, HistoryFilter{Page: 1, PageSize: 10, Network: "bep20"})
	must(err)
	if n != 21 {
		t.Fatalf("network filter total=%d", n)
	}
	_, _, err = s.OrderHistory(ctx, 0, HistoryFilter{Page: 1, PageSize: 20})
	if !errors.Is(err, ErrConfigInvalid) {
		t.Fatalf("invalid user could read global history: %v", err)
	}
	_, err = s.Order(ctx, 1, "00000000-0000-4000-8000-000000000043")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-user order lookup: %v", err)
	}
	rows, n, err := c.AdminOrderHistory(ctx, HistoryFilter{Page: 3, PageSize: 20})
	must(err)
	if n != 43 || len(rows) != 3 || rows[2].UserID != 2 {
		t.Fatalf("wrong admin page: %d %+v", n, rows)
	}
}

func TestCryptoHistoryUpgradePreservesTRC20OrdersAndCredentials(t *testing.T) {
	ctx := t.Context()
	db := cryptoTestDB(t, ctx, true)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	id := uuid.New()
	root := bytes.Repeat([]byte{0x12}, 32)
	original := profile{ProfileSummary: ProfileSummary{ID: id, Provider: ProviderCoinPayments, Region: "a"}}
	sealed, err := sealProfile(root, original, profileSecrets{ClientID: cpFixtureClient, ClientSecret: "fixture-old-secret"})
	must(err)
	_, err = db.ExecContext(ctx, `INSERT INTO crypto_recharge_profiles (id,provider,name,region,sealed,pilot_users,min_cents,max_cents,daily_cents)
        VALUES($1,'coinpayments','old profile','a',$2,ARRAY[1],100,5000,5000)`, id, sealed)
	must(err)
	orderID := uuid.New()
	_, err = db.ExecContext(ctx, `INSERT INTO crypto_recharge_merchant_orders (id,user_id,request_id,quote_id,profile_id,invoice_id,amount_cny_cents,payable_cny_cents,credit_cents,
        estimate_units,pay_units,rate,rate_updated_at,status,created_at,expires_at,completed_at)
        VALUES ($1,1,$1,'old quote',$2,gen_random_uuid(),5000,5000,5000,7500000,7520000,6.65,now(),'completed',now()-interval '2 min',now()+interval '10 min',now())`, orderID, id)
	must(err)
	_, err = db.ExecContext(ctx, `INSERT INTO crypto_recharge_merchant_receipts (tx_hash,order_id,gross_units,net_units,received_at) VALUES (repeat('a',64),$1,7520000,7500000,now())`, orderID)
	must(err)
	for _, name := range []string{"302_crypto_recharge_networks_history.sql", "303_chain_recharge_balance_gate.sql", "304_crypto_recharge_okx_scan_progress.sql", "305_crypto_recharge_okx_scan_catchup.sql"} {
		raw, err := migrations.FS.ReadFile(name)
		must(err)
		_, err = db.ExecContext(ctx, string(raw))
		must(err)
	}
	c := &Control{db: db, root: root, now: time.Now}
	got, err := c.profile(ctx, id)
	must(err)
	if len(got.Networks) != 1 || got.Networks[0] != tronNetwork {
		t.Fatalf("old profile network changed: %v", got.Networks)
	}
	sec, err := openProfile(root, got, got.sealed)
	must(err)
	if sec.ClientID != cpFixtureClient || sec.ClientSecret != "fixture-old-secret" {
		t.Fatal("legacy profile no longer decrypts")
	}
	s := NewService(db, Options{}, nil, nil, nil)
	s.control = c
	o, err := s.Order(ctx, 1, orderID.String())
	must(err)
	if o.Network != tronNetwork || o.Status != StatusCompleted || o.PayUSDT != "7.52" || o.Credit != "50.00" {
		t.Fatalf("changed earlier order: %+v", o)
	}
	detail, err := c.AdminOrderDetail(ctx, orderID)
	must(err)
	if detail.ReceivedUSDT != "7.52" || detail.NetUSDT != "7.5" || detail.TxHash == "" {
		t.Fatalf("changed earlier receipt: %+v", detail)
	}
}
