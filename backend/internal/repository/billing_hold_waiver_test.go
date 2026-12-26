package repository

import (
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func walletWaiver(t *testing.T, r *userRepository, uid int64) service.HoldWaiverRequest {
	t.Helper()
	page, err := r.ScanHoldBatch(t.Context(), 7, service.HoldCursor{WalletID: uid})
	require.NoError(t, err)
	w := service.HoldWaiverRequest{ID: page.ID, Reason: "no_statement", ConfirmDrained: true, AcceptCost: true}
	total := decimal.Zero
	for _, v := range page.Items {
		require.Equal(t, uid, v.UserID)
		if !v.Reviewable {
			continue
		}
		w.Items = append(w.Items, service.HoldWaiverItem{ReservationID: v.ReservationID, Snapshot: v.Snapshot, ErrorID: v.ErrorID})
		total = total.Add(decimal.RequireFromString(v.AmountUSD))
	}
	w.ExpectedUSD = total.StringFixed(8)
	return w
}

func TestHoldPlatformWaiverPostgres(t *testing.T) {
	r, db := batchFixture(t)
	ctx := t.Context()
	req := walletWaiver(t, r, 42)
	require.Len(t, req.Items, 2)
	receipt, err := r.WaiveBalanceHolds(ctx, 7, 42, req)
	require.NoError(t, err)
	require.Equal(t, "0.50000001", receipt.AmountUSD)
	require.Len(t, receipt.ReservationIDs, 2)
	assertProtectedBalanceState(t, db, "1", "0", 0, 0)
	replay, err := r.WaiveBalanceHolds(ctx, 7, 42, req)
	require.NoError(t, err)
	require.Equal(t, receipt, replay)
	history, err := r.ListHoldWaivers(ctx, 42, 0)
	require.NoError(t, err)
	require.Equal(t, []service.HoldWaiverReceipt{*receipt}, history)
	var n int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM billing_balance_review_audit WHERE waiver_id=$1 AND evidence_kind='platform_waiver' AND reviewer='admin:7' AND batch_id IS NULL`, req.ID).Scan(&n))
	require.Equal(t, 2, n)
	req.Reason = "goodwill"
	_, err = r.WaiveBalanceHolds(ctx, 7, 42, req)
	require.Error(t, err)
	_, err = db.Exec(`DELETE FROM ops_error_logs`)
	require.NoError(t, err)
	_, err = ImportHoldStatement(ctx, db, 55, strings.NewReader("upstream_request_id,verdict,evidence_ref\ntry-1,billed,after-waiver\n"), true)
	require.NoError(t, err)
	late, err := r.ListLateHoldCharges(ctx, 0)
	require.NoError(t, err)
	require.Len(t, late, 1)
	require.Equal(t, "platform_waiver", late[0].Source)
	require.Equal(t, req.Items[0].ReservationID, late[0].ReservationID.String())
	repo := &usageBillingRepository{db: db}
	cmd := &service.UsageBillingCommand{UserID: 42, APIKeyID: 777, RequestID: "late", BalanceCost: .1, BalanceReservationID: req.Items[0].ReservationID}
	_, err = repo.Apply(ctx, cmd)
	require.ErrorContains(t, err, "settlement blocked by platform waiver")
	_, err = repo.ApplyBatch(ctx, []*service.UsageBillingCommand{cmd, {UserID: 42, APIKeyID: 777, RequestID: "other", BalanceCost: .2}})
	require.ErrorContains(t, err, "settlement blocked by platform waiver")
	assertProtectedBalanceState(t, db, "1", "0", 0, 0)
	cost := 0.1
	queued := service.UsageBillingCommand{UserID: 42, APIKeyID: 777, AccountID: 55, RequestID: "late-queue", BalanceCost: cost, ExpectedUsageCost: &cost, BalanceReservationID: req.Items[0].ReservationID}
	queued.Normalize()
	event := service.DurableUsageEvent{Version: service.DurableUsageEventVersion, Command: queued, Usage: service.UsageLog{UserID: 42, APIKeyID: 777, AccountID: 55, RequestID: queued.RequestID, ActualCost: cost, TotalCost: cost, CreatedAt: time.Now()}}
	require.ErrorIs(t, repo.EnqueueDurableUsage(ctx, event), errDurableUsageHoldMissing)
	// An unrelated bill on this wallet is unaffected.
	cmd.BalanceReservationID = ""
	cmd.RequestID = "another-request"
	_, err = repo.Apply(ctx, cmd)
	require.NoError(t, err)
	assertProtectedBalanceState(t, db, "0.9", "0", 0, 1)
}

func TestHoldWaiverRechecksPostgres(t *testing.T) {
	r, db := batchFixture(t)
	ctx := t.Context()
	req := walletWaiver(t, r, 42)
	deny := func(actor, uid int64, w service.HoldWaiverRequest) {
		t.Helper()
		before, err := r.GetBalanceReservationSummary(ctx, 42)
		require.NoError(t, err)
		_, err = r.WaiveBalanceHolds(ctx, actor, uid, w)
		require.Error(t, err)
		after, err := r.GetBalanceReservationSummary(ctx, 42)
		require.NoError(t, err)
		require.Equal(t, before, after)
		history, err := r.ListHoldWaivers(ctx, 42, 0)
		require.NoError(t, err)
		require.Empty(t, history)
	}
	deny(0, 42, req)
	deny(7, 43, req)
	deny(7, 0, req)
	for _, change := range []func(*service.HoldWaiverRequest){
		func(w *service.HoldWaiverRequest) { w.AcceptCost = false },
		func(w *service.HoldWaiverRequest) { w.ConfirmDrained = false },
		func(w *service.HoldWaiverRequest) { w.ExpectedUSD = "0.50000000" },
		func(w *service.HoldWaiverRequest) { w.Reason = "provider_confirmed_unbilled" },
		func(w *service.HoldWaiverRequest) { w.Items[0].Snapshot = strings.Repeat("x", 64) },
		func(w *service.HoldWaiverRequest) { w.Items[1] = w.Items[0] },
	} {
		w := req
		w.Items = append([]service.HoldWaiverItem(nil), req.Items...)
		change(&w)
		deny(7, 42, w)
	}
	for _, pair := range [][2]string{
		{`UPDATE billing_balance_reservations SET deferred_request_id='task',deferred_api_key_id=777 WHERE gateway_request_id='first'`, `UPDATE billing_balance_reservations SET deferred_request_id=NULL,deferred_api_key_id=NULL`},
		{`UPDATE billing_balance_reservation_totals SET reserved_usd=1 WHERE user_id=42`, `UPDATE billing_balance_reservation_totals SET reserved_usd=0.50000001 WHERE user_id=42`},
		{`ALTER TABLE billing_balance_review_audit ADD CONSTRAINT reject_waiver CHECK (evidence_kind<>'platform_waiver')`, `ALTER TABLE billing_balance_review_audit DROP CONSTRAINT reject_waiver`},
		{`INSERT INTO billing_hold_provider_evidence(account_id,upstream_request_id,verdict,evidence_ref) VALUES ('55','try-1','billed','late-review')`, `SELECT 1`},
	} {
		_, err := db.Exec(pair[0])
		require.NoError(t, err)
		deny(7, 42, req)
		_, err = db.Exec(pair[1])
		require.NoError(t, err)
		assertProtectedBalanceState(t, db, "1", "0.50000001", 2, 0)
	}
}

func TestHoldWaiverOwnWalletPostgres(t *testing.T) {
	r, db := batchFixture(t)
	ctx := t.Context()
	_, err := db.Exec(`UPDATE users SET balance=20000 WHERE id=42;
    UPDATE billing_balance_reservations SET amount_usd=12500.00000001 WHERE gateway_request_id='first';
    UPDATE billing_balance_reservation_totals SET reserved_usd=12500.20000001 WHERE user_id=42`)
	require.NoError(t, err)
	req := walletWaiver(t, r, 42)
	require.Len(t, req.Items, 2)
	require.Equal(t, "12500.20000001", req.ExpectedUSD)
	wrong := req
	wrong.ExpectedUSD = "12500.20000000"
	_, err = r.WaiveBalanceHolds(ctx, 42, 42, wrong)
	require.Error(t, err)
	assertProtectedBalanceState(t, db, "20000", "12500.20000001", 2, 0)
	// A concurrent retry must resolve to the same receipt without a daily budget lock.
	done := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := (&userRepository{sql: db}).WaiveBalanceHolds(ctx, 42, 42, req)
			done <- err
		}()
	}
	for range 2 {
		require.NoError(t, <-done)
	}
	history, err := r.ListHoldWaivers(ctx, 42, 0)
	require.NoError(t, err)
	require.Len(t, history, 1)
	require.Equal(t, req.ID, history[0].ID)
	require.EqualValues(t, 42, history[0].UserID)
	require.Equal(t, history[0].UserID, history[0].ActorID)
	require.Equal(t, req.ExpectedUSD, history[0].AmountUSD)
	require.Len(t, history[0].ReservationIDs, 2)
	var count int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM billing_balance_review_audit WHERE user_id=42 AND reviewer='admin:42' AND waiver_id=$1 AND evidence_kind='platform_waiver'`, req.ID).Scan(&count))
	require.Equal(t, 2, count)
	assertProtectedBalanceState(t, db, "20000", "0", 0, 0)
	_, err = r.WaiveBalanceHolds(ctx, 7, 42, req)
	require.Error(t, err, "same operation ID cannot be replayed by another admin")
	other := walletWaiver(t, r, 43)
	_, err = r.WaiveBalanceHolds(ctx, 42, 43, other)
	require.NoError(t, err, "the same administrator can also release another wallet on the same day")
}

// Model a wallet with a small negative available balance. The second page's
// snapshot must expire when the first 100 holds are waived.
func TestHoldWaiverHistoricalWalletPostgres(t *testing.T) {
	db := recoveryFixture(t)
	r := &userRepository{sql: db}
	ctx := t.Context()
	_, err := db.Exec(`UPDATE users SET balance=5.49749626 WHERE id=42;
 INSERT INTO billing_balance_reservation_totals VALUES(42,5.49750833);
 INSERT INTO billing_balance_reservations(user_id,reservation_id,gateway_request_id,amount_usd,created_at)
 SELECT 42,('10000000-0000-4000-8000-'||lpad(i::text,12,'0'))::uuid,'gw-'||i,
 CASE WHEN i=150 THEN 0.13350833 ELSE 0.036 END,now()-interval '1 day' FROM generate_series(1,150) i;
 INSERT INTO ops_error_logs(user_id,api_key_id,request_id,request_path,status_code,upstream_status_code,error_phase,upstream_errors)
 SELECT 42,777,'gw-'||i,'/v1/messages',502,503,'upstream',jsonb_build_array(jsonb_build_object(
 'account_id',55,'upstream_request_id','try-'||i,'upstream_status_code',503)) FROM generate_series(1,150) i`)
	require.NoError(t, err)
	first, err := r.ScanHoldBatch(ctx, 7, service.HoldCursor{WalletID: 42})
	require.NoError(t, err)
	require.Len(t, first.Items, 100)
	require.NotNil(t, first.Next)
	require.EqualValues(t, 42, first.Next.WalletID)
	require.Equal(t, "-0.00001207", first.Items[0].Available)
	last, err := r.ScanHoldBatch(ctx, 7, *first.Next)
	require.NoError(t, err)
	require.Len(t, last.Items, 50)
	detail, err := r.BalanceHoldDetails(ctx, 42, 0)
	require.NoError(t, err)
	v := detail.Items[0]
	require.Equal(t, last.Items[49].Snapshot, v.ReviewSnapshot)
	single := service.HoldWaiverRequest{ID: uuid.New(), AcceptCost: true, ConfirmDrained: true, Reason: "legacy_holds", ExpectedUSD: v.AmountUSD,
		Items: []service.HoldWaiverItem{{ReservationID: v.ReservationID, ErrorID: v.ErrorID, Snapshot: v.ReviewSnapshot}}}
	req := walletWaiver(t, r, 42)
	require.Len(t, req.Items, 100)
	_, err = r.WaiveBalanceHolds(ctx, 7, 42, req)
	require.NoError(t, err)
	assertProtectedBalanceState(t, db, "5.49749626", "1.89750833", 50, 0)
	_, err = r.WaiveBalanceHolds(ctx, 42, 42, single)
	require.Error(t, err)
	detail, err = r.BalanceHoldDetails(ctx, 42, 0)
	require.NoError(t, err)
	single.Items[0].Snapshot = detail.Items[0].ReviewSnapshot
	_, err = r.WaiveBalanceHolds(ctx, 42, 42, single)
	require.NoError(t, err)
	assertProtectedBalanceState(t, db, "5.49749626", "1.764", 49, 0)
	req = walletWaiver(t, r, 42)
	_, err = r.WaiveBalanceHolds(ctx, 7, 42, req)
	require.NoError(t, err)
	assertProtectedBalanceState(t, db, "5.49749626", "0", 0, 0)
}

func TestHoldWaiverConcurrentReviewPostgres(t *testing.T) {
	r, db := batchFixture(t)
	ctx := t.Context()
	w := walletWaiver(t, r, 42)
	second := w
	second.ID = uuid.New()
	start := make(chan struct{})
	outcomes := make(chan error, 2)
	for actor, request := range map[int64]service.HoldWaiverRequest{7: w, 8: second} {
		go func() {
			<-start
			_, err := (&userRepository{sql: db}).WaiveBalanceHolds(ctx, actor, 42, request)
			outcomes <- err
		}()
	}
	close(start)
	firstErr, secondErr := <-outcomes, <-outcomes
	require.NotEqual(t, firstErr == nil, secondErr == nil, "only one admin may release the same holds")
	receipts, err := r.ListHoldWaivers(ctx, 42, 0)
	require.NoError(t, err)
	require.Len(t, receipts, 1)
	assertProtectedBalanceState(t, db, "1", "0", 0, 0)
}

func TestHoldInventoryPostgres(t *testing.T) {
	r, db := batchFixture(t)
	ctx := t.Context()
	_, err := db.Exec(`INSERT INTO users(id,balance) SELECT i,12 FROM generate_series(50,74) i;
 INSERT INTO billing_balance_reservation_totals SELECT i,0.6 FROM generate_series(50,74) i;
 INSERT INTO billing_balance_reservations(user_id,reservation_id,amount_usd,gateway_request_id)
 SELECT i,gen_random_uuid(),0.6,'now-'||i FROM generate_series(50,73) i;
 INSERT INTO billing_balance_reservations(user_id,reservation_id,amount_usd,gateway_request_id) VALUES(42,gen_random_uuid(),0.1,'recent');
 UPDATE billing_balance_reservation_totals SET reserved_usd=0.60000001 WHERE user_id=42;`)
	require.NoError(t, err)
	aged, err := r.BalanceHoldAlerts(ctx, service.HoldAlertQuery{})
	require.NoError(t, err)
	require.Len(t, aged, 2)
	require.Equal(t, "0.50000001", aged[0].Amount)
	require.Equal(t, "0.39999999", aged[0].Available)
	seen := map[int64]bool{}
	for _, offset := range []int{0, 20} {
		page, err := r.BalanceHoldAlerts(ctx, service.HoldAlertQuery{Offset: offset, IncludeRecent: true})
		require.NoError(t, err)
		if offset == 0 {
			require.Len(t, page, 21)
			require.EqualValues(t, 42, page[0].UserID)
			require.EqualValues(t, 3, page[0].Count)
			require.EqualValues(t, 2, page[0].AgedCount)
			require.Equal(t, "0.60000001", page[0].Amount)
		}
		for _, a := range page[:min(20, len(page))] {
			require.EqualValues(t, 27, a.TotalUsers)
			require.False(t, seen[a.UserID])
			seen[a.UserID] = true
			require.Equal(t, a.UserID == 74, a.Inconsistent)
			if a.UserID == 74 {
				require.Nil(t, a.Oldest)
				require.Zero(t, a.Count)
			}
		}
	}
	require.Len(t, seen, 27)
	one, err := r.BalanceHoldAlerts(ctx, service.HoldAlertQuery{IncludeRecent: true, UserID: 73})
	require.NoError(t, err)
	require.Len(t, one, 1)
	require.EqualValues(t, 73, one[0].UserID)
	require.Zero(t, one[0].AgedCount)
	page, err := r.BalanceHoldDetails(ctx, 73, 0)
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	require.Equal(t, "recent", page.Items[0].Disposition)
	require.Empty(t, page.Items[0].WaiverSnapshot)
}

func TestHoldFailedAttemptWaiverPostgres(t *testing.T) {
	r, db := batchFixture(t)
	ctx := t.Context()
	// One failed request with 403s, a second with no provider IDs, a third
	// correctly paired failure and an unrelated fresh hold in the same wallet.
	_, err := db.Exec(`UPDATE ops_error_logs SET upstream_status_code=403,upstream_errors='[{"account_id":459,"upstream_status_code":403,"upstream_request_id":"failed-403"}]' WHERE request_id='first';
 UPDATE ops_error_logs SET error_phase='upstream',status_code=502,upstream_status_code=503,upstream_errors='[{"account_id":875,"upstream_status_code":503}]' WHERE request_id='second';
 INSERT INTO billing_balance_reservations(user_id,reservation_id,gateway_request_id,amount_usd,created_at) VALUES
 (42,gen_random_uuid(),'unrelated',0.1,now()),(42,gen_random_uuid(),'failed',0.01,now()-interval '1 day');
 UPDATE billing_balance_reservation_totals SET reserved_usd=0.61000001 WHERE user_id=42;
 INSERT INTO ops_error_logs(user_id,api_key_id,request_id,request_path,status_code,upstream_status_code,error_phase,upstream_errors)
 VALUES(42,777,'failed','/v1/messages',502,502,'upstream','[{"account_id":411,"upstream_status_code":502,"upstream_request_id":"failed-502"}]')`)
	require.NoError(t, err)
	details, err := r.BalanceHoldDetails(ctx, 42, 0)
	require.NoError(t, err)
	scan, err := r.ScanHoldBatch(ctx, 7, service.HoldCursor{WalletID: 42})
	require.NoError(t, err)
	require.Len(t, scan.Items, 3)
	req := service.HoldWaiverRequest{ID: scan.ID, Reason: "no_statement", ConfirmDrained: true, AcceptCost: true, ExpectedUSD: "0.51000001"}
	byID := map[string]string{}
	for _, row := range scan.Items {
		require.False(t, row.Reviewable)
		require.Empty(t, row.Snapshot)
		require.Len(t, row.WaiverSnapshot, 64)
		byID[row.ReservationID] = row.WaiverSnapshot
		req.Items = append(req.Items, service.HoldWaiverItem{ReservationID: row.ReservationID, Snapshot: row.WaiverSnapshot, ErrorID: row.ErrorID})
	}
	for _, row := range details.Items {
		require.Equal(t, byID[row.ReservationID], row.WaiverSnapshot)
		if row.GatewayRequestID == "unrelated" {
			require.Empty(t, row.WaiverSnapshot)
		}
	}
	first := req.Items[0]
	_, err = r.PrepareHoldBatch(ctx, 7, service.HoldBatchRequest{ID: uuid.New(), Verified: true, Items: []service.HoldBatchSelection{{UserID: 42, ReservationID: first.ReservationID, Snapshot: first.Snapshot, Reference: "not-proof"}}})
	require.Error(t, err)
	receipt, err := r.WaiveBalanceHolds(ctx, 7, 42, req)
	require.NoError(t, err)
	require.Len(t, receipt.ReservationIDs, 3)
	assertProtectedBalanceState(t, db, "1", "0.1", 1, 0)
	var n int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM billing_balance_review_audit WHERE evidence_kind='platform_waiver' AND length(evidence_snapshot)=64 AND waiver_id=$1`, req.ID).Scan(&n))
	require.Equal(t, 3, n)
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM billing_hold_release_links WHERE user_id=42`).Scan(&n))
	require.Equal(t, 2, n, "missing provider IDs must not create synthetic links")
}

func TestHoldWaiverOnlyVetoPostgres(t *testing.T) {
	r, db := batchFixture(t)
	ctx := t.Context()
	_, err := db.Exec(`UPDATE ops_error_logs SET request_path='/v1/other' WHERE request_id='first'`)
	require.NoError(t, err)
	read := func() service.BalanceHoldReview {
		p, err := r.BalanceHoldDetails(ctx, 42, 0)
		require.NoError(t, err)
		return p.Items[0]
	}
	row := read()
	require.Equal(t, "unsupported", row.Disposition)
	require.NotEmpty(t, row.WaiverSnapshot)
	req := service.HoldWaiverRequest{ID: uuid.New(), Reason: "legacy_holds", ConfirmDrained: true, AcceptCost: true, ExpectedUSD: row.AmountUSD, Items: []service.HoldWaiverItem{{ReservationID: row.ReservationID, ErrorID: row.ErrorID, Snapshot: row.WaiverSnapshot}}}
	for _, change := range [][2]string{
		{`UPDATE ops_error_logs SET status_code=200 WHERE request_id='first'`, `UPDATE ops_error_logs SET status_code=502 WHERE request_id='first'`},
		{`UPDATE ops_error_logs SET upstream_status_code=200 WHERE request_id='first'`, `UPDATE ops_error_logs SET upstream_status_code=503 WHERE request_id='first'`},
		{`INSERT INTO billing_usage_settlement_jobs(user_id,reservation_id,request_id,api_key_id,fingerprint,payload) SELECT user_id,reservation_id,'try-1',777,'test','{}' FROM billing_balance_reservations WHERE gateway_request_id='second'`, `DELETE FROM billing_usage_settlement_jobs`},
		{`INSERT INTO billing_hold_provider_evidence(account_id,upstream_request_id,verdict,evidence_ref) VALUES('55','try-1','billed','confirmed')`, `DELETE FROM billing_hold_provider_evidence`},
		{`UPDATE ops_error_logs SET created_at=now() WHERE request_id='first'`, `UPDATE ops_error_logs SET created_at=now()-interval '22 hours' WHERE request_id='first'`},
	} {
		_, err = db.Exec(change[0])
		require.NoError(t, err)
		require.Empty(t, read().WaiverSnapshot, change[0])
		_, err = r.WaiveBalanceHolds(ctx, 7, 42, req)
		require.Error(t, err)
		assertProtectedBalanceState(t, db, "1", "0.50000001", 2, 0)
		_, err = db.Exec(change[1])
		require.NoError(t, err)
	}
	// A waiver-only snapshot must remain invalid after the usage row expires.
	for _, stmt := range []string{`INSERT INTO usage_logs(request_id,api_key_id,actual_cost) VALUES('client:c1',777,0)`, `DELETE FROM usage_logs`} {
		_, err = db.Exec(stmt)
		require.NoError(t, err)
		requireHoldBlocked(t, read())
		_, err = r.WaiveBalanceHolds(ctx, 7, 42, req)
		require.Error(t, err)
		assertProtectedBalanceState(t, db, "1", "0.50000001", 2, 0)
	}
	require.NoError(t, r.saveReleaseProof(ctx, 42, []string{row.ReservationID}, "never_sent"))
	require.Empty(t, read().WaiverSnapshot)
	require.Equal(t, "recovery_managed", read().Disposition)
}
