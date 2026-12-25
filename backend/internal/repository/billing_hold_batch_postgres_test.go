package repository

import (
	"context"
	"database/sql"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func batchFixture(t *testing.T) (*userRepository, *sql.DB) {
	t.Helper()
	db := recoveryFixture(t)
	_, err := db.Exec(`INSERT INTO billing_balance_reservation_totals VALUES(42,0.50000001),(43,0.4);
        INSERT INTO billing_balance_reservations(user_id,reservation_id,gateway_request_id,amount_usd,created_at) VALUES
        (42,'10000000-0000-4000-8000-000000000001','first',0.30000001,now()-interval '1 day'),
        (42,'10000000-0000-4000-8000-000000000002','second',0.2,now()-interval '1 day'),
        (43,'10000000-0000-4000-8000-000000000003','third',0.3,now()-interval '1 day'),
        (43,'10000000-0000-4000-8000-000000000004','unknown',0.1,now()-interval '1 day');
        INSERT INTO ops_error_logs(user_id,api_key_id,request_id,client_request_id,request_path,status_code,upstream_status_code,error_phase,upstream_errors) VALUES
        (42,777,'first','c1','/v1/messages',502,503,'upstream','[{"account_id":55,"upstream_request_id":"try-1","upstream_status_code":503},{"account_id":56,"upstream_request_id":"try-2","upstream_status_code":503}]'),
        (42,777,'second','c2','/v1/messages',400,NULL,'request',NULL),
        (43,778,'third','c3','/v1/messages',400,NULL,'request',NULL);`)
	require.NoError(t, err)
	return &userRepository{sql: db}, db
}

func batchSelection(t *testing.T, r *userRepository) service.HoldBatchRequest {
	t.Helper()
	scan, err := r.ScanHoldBatch(t.Context(), 7, service.HoldCursor{})
	require.NoError(t, err)
	require.Len(t, scan.Items, 4)
	require.Equal(t, "upstream_review", scan.Items[0].Disposition)
	require.Equal(t, "ambiguous_request", scan.Items[3].Disposition)
	require.False(t, scan.Items[3].Reviewable)
	request := service.HoldBatchRequest{ID: scan.ID, Verified: true}
	for _, row := range scan.Items[:3] {
		require.True(t, row.Reviewable)
		request.Items = append(request.Items, service.HoldBatchSelection{UserID: row.UserID, ReservationID: row.ReservationID, Snapshot: row.Snapshot, Reference: "external-" + row.GatewayRequestID})
	}
	return request
}

func checkBatchState(t *testing.T, db *sql.DB, applied bool) {
	t.Helper()
	var balances, totals, details string
	var receipts int
	require.NoError(t, db.QueryRow(`SELECT (SELECT sum(balance)::text FROM users WHERE id IN (42,43)), (SELECT sum(reserved_usd)::text FROM billing_balance_reservation_totals), (SELECT sum(amount_usd)::text FROM billing_balance_reservations), (SELECT count(*) FROM billing_balance_review_audit)`).Scan(&balances, &totals, &details, &receipts))
	require.Equal(t, "2.00000000", balances)
	require.Equal(t, totals, details)
	if applied {
		require.Equal(t, "0.10000000", totals)
		require.Equal(t, 3, receipts)
	} else {
		require.Equal(t, "0.90000001", totals)
		require.Zero(t, receipts)
	}
}

func TestHoldBatchPreviewAndReplayPostgres(t *testing.T) {
	r, db := batchFixture(t)
	ctx := t.Context()
	req := batchSelection(t, r)
	preview, err := r.PrepareHoldBatch(ctx, 7, req)
	require.NoError(t, err)
	require.Equal(t, "0.80000001", preview.AmountUSD)
	require.Equal(t, 2, preview.Users)
	require.Equal(t, 3, preview.Count)
	require.Nil(t, preview.AppliedAt)
	again, err := r.PrepareHoldBatch(ctx, 7, req)
	require.NoError(t, err)
	require.Equal(t, preview.Digest, again.Digest)
	req.Items[1].Reference = "other-case"
	_, err = r.PrepareHoldBatch(ctx, 7, req)
	require.Error(t, err)
	confirmation := service.HoldBatchConfirmation{Digest: preview.Digest, Verified: true, ConfirmDrained: true}
	for _, actor := range []int64{0, -1} {
		_, err = r.ApplyHoldBatch(ctx, actor, preview.ID, confirmation)
		require.Error(t, err)
	}
	bad := confirmation
	bad.Digest = "wrong"
	_, err = r.ApplyHoldBatch(ctx, 8, preview.ID, bad)
	require.Error(t, err)
	checkBatchState(t, db, false)
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			_, err := (&userRepository{sql: db}).ApplyHoldBatch(ctx, 8, preview.ID, confirmation)
			results <- err
		})
	}
	wg.Wait()
	close(results)
	for err := range results {
		require.NoError(t, err)
	}
	receipt, err := r.ApplyHoldBatch(ctx, 8, preview.ID, confirmation)
	require.NoError(t, err)
	require.NotNil(t, receipt.AppliedAt)
	require.EqualValues(t, 8, receipt.AppliedBy)
	checkBatchState(t, db, true)
	var count int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM billing_balance_review_audit WHERE batch_id=$1 AND reviewer='admin:8'`, preview.ID).Scan(&count))
	require.Equal(t, 3, count)
}

func TestHoldBatchSingleAdminPostgres(t *testing.T) {
	r, db := batchFixture(t)
	ctx := t.Context()
	req := batchSelection(t, r)
	_, err := r.PrepareHoldBatch(ctx, 0, req)
	require.Error(t, err, "an authenticated operator is required")
	preview, err := r.PrepareHoldBatch(ctx, 42, req)
	require.NoError(t, err)
	require.True(t, preview.CanApply)
	saved, err := r.GetHoldBatch(ctx, 42, preview.ID)
	require.NoError(t, err)
	require.True(t, saved.CanApply)
	for _, owner := range []int64{42, 43} {
		view, err := r.GetHoldBatch(ctx, owner, preview.ID)
		require.NoError(t, err)
		require.True(t, view.CanApply)
	}
	confirm := service.HoldBatchConfirmation{Digest: saved.Digest, Verified: true}
	_, err = r.ApplyHoldBatch(ctx, 42, saved.ID, confirm)
	require.Error(t, err, "preview is not drain confirmation")
	checkBatchState(t, db, false)
	confirm.ConfirmDrained = true
	_, err = db.Exec(`UPDATE billing_balance_reservations SET amount_usd = amount_usd + 0.00000001 WHERE gateway_request_id='first';
        UPDATE billing_balance_reservation_totals SET reserved_usd=reserved_usd+0.00000001 WHERE user_id=42`)
	require.NoError(t, err)
	_, err = r.ApplyHoldBatch(ctx, 42, saved.ID, confirm)
	require.Error(t, err, "even a self-release must reject a changed amount")
	_, err = db.Exec(`UPDATE billing_balance_reservations SET amount_usd = amount_usd - 0.00000001 WHERE gateway_request_id='first';
        UPDATE billing_balance_reservation_totals SET reserved_usd=reserved_usd-0.00000001 WHERE user_id=42`)
	require.NoError(t, err)
	checkBatchState(t, db, false)
	receipt, err := r.ApplyHoldBatch(ctx, 42, saved.ID, confirm)
	require.NoError(t, err)
	require.EqualValues(t, 42, receipt.PreparedBy)
	require.Equal(t, receipt.PreparedBy, receipt.AppliedBy)
	require.NotNil(t, receipt.AppliedAt)
	require.False(t, receipt.CanApply)
	replay, err := r.ApplyHoldBatch(ctx, 42, saved.ID, confirm)
	require.NoError(t, err)
	require.Equal(t, receipt.AppliedAt, replay.AppliedAt)
	checkBatchState(t, db, true)
	var audits int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM billing_balance_review_audit WHERE batch_id=$1 AND reviewer='admin:42'`, saved.ID).Scan(&audits))
	require.Equal(t, 3, audits)
}

func TestHoldBatchRevalidationRollbackPostgres(t *testing.T) {
	r, db := batchFixture(t)
	ctx := context.Background()
	req := batchSelection(t, r)
	batch, err := r.PrepareHoldBatch(ctx, 7, req)
	require.NoError(t, err)
	confirm := service.HoldBatchConfirmation{Digest: batch.Digest, Verified: true, ConfirmDrained: true}
	for _, tc := range []struct{ setup, undo string }{
		{`INSERT INTO usage_logs(request_id,api_key_id,actual_cost) VALUES('client:c1',777,0)`, `DELETE FROM usage_logs`},
		{`INSERT INTO usage_billing_dedup_archive(request_id,api_key_id,request_fingerprint) VALUES('try-1',777,'abc')`, `DELETE FROM usage_billing_dedup_archive`},
		{`INSERT INTO ops_billing_intents(user_id,api_key_id,request_id,request_fingerprint,operation,payload) VALUES(43,778,'client:c3','abc','usage','{}')`, `DELETE FROM ops_billing_intents`},
		{`UPDATE ops_error_logs SET client_request_id='changed' WHERE id=1`, `UPDATE ops_error_logs SET client_request_id='c1' WHERE id=1`},
		{`UPDATE ops_error_logs SET upstream_errors=jsonb_set(upstream_errors,'{0,account_id}','91') WHERE id=1`, `UPDATE ops_error_logs SET upstream_errors=jsonb_set(upstream_errors,'{0,account_id}','55') WHERE id=1`},
		{`UPDATE users SET ops_ledger_coverage_gap=true WHERE id=43`, `UPDATE users SET ops_ledger_coverage_gap=false WHERE id=43`},
		{`UPDATE billing_balance_reservations SET deferred_api_key_id=778,deferred_request_id='job' WHERE gateway_request_id='third'`, `UPDATE billing_balance_reservations SET deferred_api_key_id=NULL,deferred_request_id=NULL`},
		{`INSERT INTO billing_usage_settlement_jobs(user_id,reservation_id,request_id,api_key_id,fingerprint,payload) SELECT user_id,reservation_id,'x',778,'abc','{}' FROM billing_balance_reservations WHERE gateway_request_id='unknown'`, `DELETE FROM billing_usage_settlement_jobs`},
		{`UPDATE billing_balance_reservations SET created_at=now() WHERE gateway_request_id='unknown'`, `UPDATE billing_balance_reservations SET created_at=now()-interval '1 day' WHERE gateway_request_id='unknown'`},
		{`ALTER TABLE billing_balance_reservation_totals ADD CONSTRAINT test_guard CHECK(user_id<>43 OR reserved_usd>=0.4)`, `ALTER TABLE billing_balance_reservation_totals DROP CONSTRAINT test_guard`},
	} {
		_, err = db.Exec(tc.setup)
		require.NoError(t, err)
		_, err = r.ApplyHoldBatch(ctx, 8, batch.ID, confirm)
		require.Error(t, err, tc.setup)
		_, err = db.Exec(tc.undo)
		require.NoError(t, err)
		checkBatchState(t, db, false)
	}
	_, err = r.ApplyHoldBatch(ctx, 8, batch.ID, confirm)
	require.NoError(t, err)
	checkBatchState(t, db, true)
}

func TestHoldBatchNoProofNoReleasePostgres(t *testing.T) {
	r, db := batchFixture(t)
	ctx := t.Context()
	for _, change := range []func(*service.HoldBatchRequest){
		func(v *service.HoldBatchRequest) { v.Verified = false },
		func(v *service.HoldBatchRequest) { v.Items[0].Reference = "" },
		func(v *service.HoldBatchRequest) { v.Items[0].Reference = v.Items[1].Reference },
		func(v *service.HoldBatchRequest) { v.Items[0] = v.Items[1] },
		func(v *service.HoldBatchRequest) { v.Items[0].Snapshot = v.Items[2].Snapshot },
		func(v *service.HoldBatchRequest) { v.Items[2].ReservationID = "10000000-0000-4000-8000-000000000004" },
		func(v *service.HoldBatchRequest) { v.ID = uuid.Nil },
	} {
		req := batchSelection(t, r)
		change(&req)
		_, err := r.PrepareHoldBatch(ctx, 7, req)
		require.Error(t, err)
	}
	checkBatchState(t, db, false)
}

func TestHoldBatchPaginationAndIsolationPostgres(t *testing.T) {
	r, db := batchFixture(t)
	ctx := t.Context()
	_, err := db.Exec(`INSERT INTO billing_balance_reservations(user_id,reservation_id,amount_usd,gateway_request_id,created_at)
      SELECT 43,('20000000-0000-4000-8000-'||lpad(i::text,12,'0'))::uuid,0.00000001,'missing-'||i,now()-interval '4 hours' FROM generate_series(1,98) i;
      UPDATE billing_balance_reservation_totals SET reserved_usd=0.40000098 WHERE user_id=43`)
	require.NoError(t, err)
	page, err := r.ScanHoldBatch(ctx, 42, service.HoldCursor{})
	require.NoError(t, err)
	require.Len(t, page.Items, 100)
	require.NotNil(t, page.Next)
	require.True(t, page.Items[0].Reviewable)
	require.Equal(t, "upstream_review", page.Items[0].Disposition)
	require.NotEmpty(t, page.Items[0].Snapshot)
	require.True(t, page.Items[2].Reviewable, "use full wallet, not selected page total")
	require.Equal(t, "0.40000098", page.Items[2].ReservedTotal)
	tail, err := r.ScanHoldBatch(ctx, 42, *page.Next)
	require.NoError(t, err)
	require.Len(t, tail.Items, 2)
	require.Nil(t, tail.Next)
	require.Equal(t, "missing-97", tail.Items[0].GatewayRequestID)
	require.NotEqual(t, page.ID, tail.ID)
	_, err = r.ScanHoldBatch(ctx, 42, service.HoldCursor{Before: time.Now()})
	require.Error(t, err)
	var n int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM billing_balance_review_batches`).Scan(&n))
	require.Zero(t, n)
}

func TestHoldBatchHistoryLockAndExpiryPostgres(t *testing.T) {
	r, db := batchFixture(t)
	ctx := t.Context()
	req := batchSelection(t, r)
	preview, err := r.PrepareHoldBatch(ctx, 7, req)
	require.NoError(t, err)
	require.True(t, preview.CanApply)
	checkBatchState(t, db, false)
	history, err := r.ListHoldBatches(ctx, 0)
	require.NoError(t, err)
	require.Len(t, history, 1)
	require.Empty(t, history[0].Items)
	require.Equal(t, preview.ID, history[0].ID)
	b, err := r.GetHoldBatch(ctx, 8, preview.ID)
	require.NoError(t, err)
	require.True(t, b.CanApply)
	require.Equal(t, req.Items[0].Reference, b.Items[0].Reference)
	require.Contains(t, string(b.Items[0].Attempts), "try-1")
	confirm := service.HoldBatchConfirmation{Verified: true, ConfirmDrained: true, Digest: b.Digest}
	for _, query := range []string{`SELECT pg_advisory_xact_lock(` + billingBalanceHoldLock + `)`, `SELECT * FROM billing_balance_reservations WHERE user_id=$1 FOR UPDATE`} {
		tx, err := db.Begin()
		require.NoError(t, err)
		_, err = tx.Exec(query, 43)
		require.NoError(t, err)
		_, err = r.ApplyHoldBatch(ctx, 8, b.ID, confirm)
		require.NoError(t, tx.Rollback())
		require.Error(t, err)
		checkBatchState(t, db, false)
	}
	for _, change := range []service.HoldBatchConfirmation{{Digest: confirm.Digest, Verified: true}, {Digest: confirm.Digest, ConfirmDrained: true}, {Digest: strings.Repeat("0", 64), Verified: true, ConfirmDrained: true}} {
		_, err = r.ApplyHoldBatch(ctx, 8, b.ID, change)
		require.Error(t, err)
	}
	_, err = db.Exec(`UPDATE billing_balance_review_batches SET expires_at=now()-interval '1 minute'`)
	require.NoError(t, err)
	_, err = r.ApplyHoldBatch(ctx, 8, b.ID, confirm)
	require.Error(t, err)
	expired, err := r.GetHoldBatch(ctx, 8, b.ID)
	require.NoError(t, err)
	require.True(t, expired.Expired)
	require.False(t, expired.CanApply)
	checkBatchState(t, db, false)
}

func TestHoldBatchInterleavedSettlementPostgres(t *testing.T) {
	db := durableUsageTestDB(t)
	event := makeDurableUsageEvent(t, db, "interleaved", 42, .25)
	tx, err := db.Begin()
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.Exec(`SELECT reservation_id FROM billing_balance_reservations WHERE user_id=42 FOR UPDATE`)
	require.NoError(t, err)
	producer := &usageBillingRepository{db: db}
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	require.Error(t, producer.EnqueueDurableUsage(ctx, event), "an in-flight review must not allow an orphaned settlement job")
	require.NoError(t, tx.Rollback())
	var n int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM billing_usage_settlement_jobs`).Scan(&n))
	require.Zero(t, n)
	require.NoError(t, producer.EnqueueDurableUsage(t.Context(), event))
	result, err := producer.SettleDurableUsageBatch(t.Context(), 4)
	require.NoError(t, err)
	require.Equal(t, 1, result.Processed)
	assertProtectedBalanceState(t, db, "0.75", "0", 0, 1)
}

// Synthetic distribution, not reconstructed usage: only the count, total and
// ledger balance reproduce the observed admission failure. The 50 unmatched
// holds must survive even when the first review fills an entire page.
func TestHoldBatchPartialRecoveryPostgres(t *testing.T) {
	r, db := batchFixture(t)
	ctx := t.Context()
	_, err := db.Exec(`INSERT INTO users(id,balance) VALUES(138,5.49749626);
        INSERT INTO billing_balance_reservation_totals VALUES(138,5.49750833);
        INSERT INTO billing_balance_reservations(user_id,reservation_id,gateway_request_id,amount_usd,created_at)
        SELECT 138,('30000000-0000-4000-8000-'||lpad(i::text,12,'0'))::uuid,'sample-'||i,
        CASE WHEN i<150 THEN 0.03 ELSE 1.02750833 END,now()-interval '1 day' FROM generate_series(1,150) i;
        INSERT INTO ops_error_logs(user_id,api_key_id,request_id,client_request_id,request_path,status_code,error_phase)
        SELECT 138,724,'sample-'||i,'test-'||i,'/v1/responses',400,'request' FROM generate_series(1,100) i`)
	require.NoError(t, err)
	wallet := func(reserved, available string, count int64) {
		s, err := r.GetBalanceReservationSummary(ctx, 138)
		require.NoError(t, err)
		require.Equal(t, "5.49749626", s.Balance)
		require.Equal(t, reserved, s.Reserved)
		require.Equal(t, available, s.Available)
		require.Equal(t, count, s.Count)
	}
	wallet("5.49750833", "-0.00001207", 150)
	require.NoError(t, r.RecoverBalanceHolds(ctx))
	wallet("5.49750833", "-0.00001207", 150)
	scan, err := r.ScanHoldBatch(ctx, 7, service.HoldCursor{Before: time.Now().Add(-2 * time.Hour), AfterUserID: 43, AfterReservationID: uuid.MustParse("10000000-0000-4000-8000-000000000004")})
	require.NoError(t, err)
	require.Len(t, scan.Items, 100)
	require.NotNil(t, scan.Next)
	req := service.HoldBatchRequest{ID: scan.ID, Verified: true}
	for _, row := range scan.Items {
		require.True(t, row.Reviewable)
		req.Items = append(req.Items, service.HoldBatchSelection{UserID: row.UserID, ReservationID: row.ReservationID, Snapshot: row.Snapshot, Reference: "test-" + row.GatewayRequestID})
	}
	b, err := r.PrepareHoldBatch(ctx, 7, req)
	require.NoError(t, err)
	require.Equal(t, "3.00000000", b.AmountUSD)
	wallet("5.49750833", "-0.00001207", 150)
	confirm := service.HoldBatchConfirmation{Digest: b.Digest, Verified: true, ConfirmDrained: true}
	_, err = r.ApplyHoldBatch(ctx, 8, b.ID, confirm)
	require.NoError(t, err)
	wallet("2.49750833", "2.99998793", 50)
	tail, err := r.ScanHoldBatch(ctx, 7, *scan.Next)
	require.NoError(t, err)
	require.Len(t, tail.Items, 50)
	for _, row := range tail.Items {
		require.False(t, row.Reviewable)
	}
	receipt, err := r.GetHoldBatch(ctx, 8, b.ID)
	require.NoError(t, err)
	require.NotNil(t, receipt.AppliedAt)
	require.False(t, receipt.CanApply)
	_, err = r.ApplyHoldBatch(ctx, 9, b.ID, confirm)
	require.Error(t, err)
	wallet("2.49750833", "2.99998793", 50)
}

func TestHoldBatchRequiresAllReceiptsPostgres(t *testing.T) {
	r, db := batchFixture(t)
	ctx := t.Context()
	b, err := r.PrepareHoldBatch(ctx, 7, batchSelection(t, r))
	require.NoError(t, err)
	_, err = db.Exec(`CREATE FUNCTION omit_review_row() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NULL; END $$;
       CREATE TRIGGER omit_one BEFORE INSERT ON billing_balance_review_audit FOR EACH ROW WHEN (NEW.user_id=43) EXECUTE FUNCTION omit_review_row()`)
	require.NoError(t, err)
	_, err = r.ApplyHoldBatch(ctx, 8, b.ID, service.HoldBatchConfirmation{Digest: b.Digest, Verified: true, ConfirmDrained: true})
	require.Error(t, err)
	checkBatchState(t, db, false)
}
