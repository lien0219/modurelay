package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"sync"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func exceptionRequest(row service.BalanceHoldReview) service.HoldWaiverRequest {
	return service.HoldWaiverRequest{ID: uuid.New(), ExpectedUSD: row.AmountUSD, Reason: "legacy_holds", ExceptionKind: row.ExceptionKind,
		RiskReference: "review-" + uuid.NewString(), ConfirmDrained: true, AcceptCost: true, AcceptUnverified: true,
		Items: []service.HoldWaiverItem{{ReservationID: row.ReservationID, ErrorID: row.ErrorID, Snapshot: row.ExceptionSnapshot}}}
}

func TestHoldExceptionOrphansPostgres(t *testing.T) {
	r, db := batchFixture(t)
	ctx := t.Context()
	// Truly absent logs are different from deleted evidence after migration 329.
	_, err := db.Exec(`UPDATE billing_balance_reservations SET gateway_request_id='legacy-'||gateway_request_id,created_at=now()-interval '3 days' WHERE user_id=42;
      INSERT INTO ops_system_logs VALUES('legacy-first',42,'trace-1',777),('legacy-first',42,'trace-1',777),('legacy-first',43,'another-user',345);`)
	require.NoError(t, err)
	page, err := r.BalanceHoldDetails(ctx, 42, 0)
	require.NoError(t, err)
	require.Len(t, page.Items, 2)
	a, b := page.Items[0], page.Items[1]
	require.Equal(t, "trace_only", a.Diagnosis.Reason)
	require.Equal(t, "missing_ops", b.Diagnosis.Reason)
	for _, row := range page.Items {
		require.Equal(t, "orphan", row.ExceptionKind)
		require.Len(t, row.ExceptionSnapshot, 64)
		require.False(t, row.Reviewable)
		require.Empty(t, row.WaiverSnapshot)
		require.Empty(t, row.ReviewSnapshot)
		require.Zero(t, row.ErrorID)
	}
	serialized, err := json.Marshal(page)
	require.NoError(t, err)
	require.NotContains(t, string(serialized), "trace-1")
	req := exceptionRequest(a)
	req.ExpectedUSD = "0.50000001"
	req.Items = append(req.Items, exceptionRequest(b).Items...)
	deny := func(w service.HoldWaiverRequest) {
		t.Helper()
		_, err := r.WaiveBalanceHolds(ctx, 7, 42, w)
		require.Error(t, err)
		h, err := r.ListHoldWaivers(ctx, 42, 0)
		require.NoError(t, err)
		require.Empty(t, h)
	}
	bad := req
	bad.AcceptUnverified = false
	deny(bad)
	bad = req
	bad.RiskReference = ""
	deny(bad)
	bad = req
	bad.ExceptionKind = "zero_usage"
	deny(bad)
	bad = req
	bad.ExceptionKind = ""
	bad.RiskReference = ""
	bad.AcceptUnverified = false
	deny(bad)
	_, err = db.Exec(`INSERT INTO usage_billing_dedup_archive(request_id,api_key_id,request_fingerprint,created_at,observation_user_id,balance_cost) VALUES('client:trace-1',777,'paid',now(),42,0.12)`)
	require.NoError(t, err)
	deny(req)
	page, err = r.BalanceHoldDetails(ctx, 42, 0)
	require.NoError(t, err)
	require.Equal(t, "balance_charged", page.Items[0].Diagnosis.Reason)
	require.Empty(t, page.Items[0].ExceptionSnapshot)
	_, err = db.Exec(`DELETE FROM usage_billing_dedup_archive`)
	require.NoError(t, err)
	got, err := r.WaiveBalanceHolds(ctx, 7, 42, req)
	require.NoError(t, err)
	require.Equal(t, req.RiskReference, got.RiskReference)
	again, err := r.WaiveBalanceHolds(ctx, 7, 42, req)
	require.NoError(t, err)
	require.Equal(t, got, again)
	assertProtectedBalanceState(t, db, "1", "0", 0, 0)
	var n int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM billing_balance_review_audit WHERE user_id=42 AND evidence_kind='platform_waiver' AND exception_kind='orphan' AND error_id IS NULL AND waiver_id=$1`, req.ID).Scan(&n))
	require.Equal(t, 2, n)
	_, err = (&usageBillingRepository{db: db}).Apply(ctx, &service.UsageBillingCommand{UserID: 42, APIKeyID: 777, RequestID: "late", BalanceCost: .15, BalanceReservationID: a.ReservationID})
	require.ErrorContains(t, err, "settlement blocked by platform waiver")
	assertProtectedBalanceState(t, db, "1", "0", 0, 0)
}

// Match the historical failure: the charge did commit, but its cost was zero
// and the older billing command had no reservation ID. Same key and user alone
// are not sufficient to release. All money and token fields must be present.
func historicalZeroFixture(t *testing.T) (*userRepository, *sql.DB) {
	t.Helper()
	r, db := batchFixture(t)
	_, err := db.Exec(`UPDATE billing_balance_reservations SET created_at=now()-interval '3 days' WHERE user_id=42;
    UPDATE ops_error_logs SET created_at=now()-interval '2 days',upstream_status_code=502,upstream_errors=NULL,request_path='/v1/responses' WHERE request_id='first';
    INSERT INTO usage_logs(user_id,api_key_id,request_id,model,actual_cost,total_cost,rate_multiplier,input_tokens,output_tokens,cache_creation_tokens,cache_read_tokens,image_input_tokens,image_output_tokens,image_count,video_count,created_at)
    VALUES(42,777,'client:c1','sample',0,0,0.27,0,0,0,0,0,0,0,0,now()-interval '2 days');
    INSERT INTO usage_billing_dedup(api_key_id,request_id,request_fingerprint,observation_user_id,observation_operation,expected_usage_cost,balance_cost,subscription_cost,created_at)
    VALUES(777,'client:c1','f',42,'usage',0,0,0,now()-interval '2 days');
    INSERT INTO ops_billing_intents(user_id,api_key_id,request_id,request_fingerprint,operation,state,payload,created_at)
    VALUES(42,777,'client:c1','f','usage','committed','{}',now()-interval '2 days');`)
	require.NoError(t, err)
	return r, db
}

func TestHoldExceptionHistoricalZeroPostgres(t *testing.T) {
	r, db := historicalZeroFixture(t)
	ctx := t.Context()
	read := func() service.BalanceHoldReview {
		t.Helper()
		p, err := r.BalanceHoldDetails(ctx, 42, 0)
		require.NoError(t, err)
		return p.Items[0]
	}
	row := read()
	require.Equal(t, "zero_usage", row.ExceptionKind)
	require.Equal(t, "0.00000000", row.Diagnosis.BalanceCost)
	require.Len(t, row.ExceptionSnapshot, 64)
	require.Empty(t, row.WaiverSnapshot)
	require.False(t, row.Reviewable)
	scan, err := r.ScanHoldBatch(ctx, 7, service.HoldCursor{WalletID: 42})
	require.NoError(t, err)
	require.Equal(t, row.ExceptionSnapshot, scan.Items[0].ExceptionSnapshot)
	w := exceptionRequest(row)
	ordinary := w
	ordinary.ExceptionKind = ""
	ordinary.RiskReference = ""
	ordinary.AcceptUnverified = false
	_, err = r.WaiveBalanceHolds(ctx, 7, 42, ordinary)
	require.Error(t, err)
	for _, change := range [][2]string{
		{`UPDATE usage_logs SET subscription_id=99`, `UPDATE usage_logs SET subscription_id=NULL`},
		{`UPDATE usage_logs SET output_tokens=1`, `UPDATE usage_logs SET output_tokens=0`},
		{`UPDATE usage_logs SET image_input_tokens=1`, `UPDATE usage_logs SET image_input_tokens=0`},
		{`UPDATE usage_logs SET rate_multiplier=0`, `UPDATE usage_logs SET rate_multiplier=.27`},
		{`UPDATE usage_billing_dedup SET balance_cost=NULL`, `UPDATE usage_billing_dedup SET balance_cost=0`},
		{`UPDATE usage_billing_dedup SET subscription_cost=.25`, `UPDATE usage_billing_dedup SET subscription_cost=0`},
		{`UPDATE ops_billing_intents SET state='failed'`, `UPDATE ops_billing_intents SET state='committed'`},
		{`UPDATE ops_billing_intents SET state='pending'`, `UPDATE ops_billing_intents SET state='committed'`},
		{`UPDATE ops_billing_intents SET payload='{"BalanceReservationID":"other"}'`, `UPDATE ops_billing_intents SET payload='{}'`},
		{`UPDATE ops_error_logs SET status_code=200 WHERE request_id='first'`, `UPDATE ops_error_logs SET status_code=502 WHERE request_id='first'`},
		{`UPDATE ops_error_logs SET created_at=now()-interval '3 hours' WHERE request_id='first'`, `UPDATE ops_error_logs SET created_at=now()-interval '2 days' WHERE request_id='first'`},
		{`INSERT INTO billing_usage_settlement_jobs(user_id,reservation_id,api_key_id,request_id,fingerprint,payload) VALUES(42,gen_random_uuid(),777,'other','f','{}')`, `DELETE FROM billing_usage_settlement_jobs`},
	} {
		_, err = db.Exec(change[0])
		require.NoError(t, err)
		require.Empty(t, read().ExceptionSnapshot, change[0])
		_, err = r.WaiveBalanceHolds(ctx, 7, 42, w)
		require.Error(t, err)
		assertProtectedBalanceState(t, db, "1", "0.50000001", 2, 1)
		_, err = db.Exec(change[1])
		require.NoError(t, err)
	}
	_, err = r.WaiveBalanceHolds(ctx, 7, 42, w)
	require.Error(t, err, "changed timestamp invalidates the old snapshot")
	_, err = r.WaiveBalanceHolds(ctx, 7, 42, exceptionRequest(read()))
	require.NoError(t, err)
	assertProtectedBalanceState(t, db, "1", "0.2", 1, 1)
}

func TestHoldExceptionWire200AndLateStatementPostgres(t *testing.T) {
	r, db := batchFixture(t)
	ctx := t.Context()
	_, err := db.Exec(`UPDATE billing_balance_reservations SET created_at=now()-interval '3 days' WHERE user_id=42;
       UPDATE ops_error_logs SET created_at=now()-interval '2 days',status_code=200,upstream_status_code=502,upstream_errors='[{"account_id":55,"upstream_request_id":"attempt","upstream_status_code":502}]' WHERE request_id='first'`)
	require.NoError(t, err)
	p, err := r.BalanceHoldDetails(ctx, 42, 0)
	require.NoError(t, err)
	row := p.Items[0]
	require.Equal(t, "upstream_uncertain", row.ExceptionKind)
	require.Empty(t, row.WaiverSnapshot)
	_, err = r.WaiveBalanceHolds(ctx, 7, 42, exceptionRequest(row))
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO billing_hold_provider_evidence(account_id,upstream_request_id,verdict,evidence_ref) VALUES('55','attempt','billed','late-risk')`)
	require.NoError(t, err)
	late, err := r.ListLateHoldCharges(ctx, 0)
	require.NoError(t, err)
	require.Len(t, late, 1)
	require.Equal(t, "platform_waiver", late[0].Source)
	assertProtectedBalanceState(t, db, "1", "0.2", 1, 0)
}

func TestHoldAdmissionAndReviewEventPostgres(t *testing.T) {
	db := recoveryFixture(t)
	ctx := t.Context()
	r := &userRepository{sql: db}
	a := service.DurableBalanceBatchItem{ReservationID: uuid.NewString(), APIKeyID: 777, ClientID: "cid-one", Model: "sample", Route: "/v1/responses", GatewayRequestID: "gw-one", Amount: decimal.RequireFromString("0.31")}
	b := a
	b.ReservationID = uuid.NewString()
	b.ClientID = "cid-two"
	b.GatewayRequestID = "gw-two"
	b.Amount = decimal.RequireFromString("0.24")
	ok, err := r.ReserveDurableBalanceItem(ctx, 42, a, decimal.Zero, false)
	require.NoError(t, err)
	require.True(t, ok)
	_, err = r.ReserveDurableBalanceBatch(ctx, 42, decimal.Zero, []service.DurableBalanceBatchItem{b})
	require.NoError(t, err)
	_, err = db.Exec(`UPDATE billing_balance_reservations SET created_at=now()-interval '2 days' WHERE gateway_request_id='gw-one'`)
	require.NoError(t, err)
	summary, err := r.GetBalanceReservationSummary(ctx, 42)
	require.NoError(t, err)
	require.Equal(t, "0.31000000", summary.AgedUSD)
	require.Equal(t, "0.24000000", summary.RecentUSD)
	require.Equal(t, "0.45000000", summary.Available)
	billing := NewUsageBillingRepository(nil, db)
	cost := 0.0
	cmd := func(i service.DurableBalanceBatchItem) *service.UsageBillingCommand {
		return &service.UsageBillingCommand{UserID: 42, AccountID: 55, APIKeyID: 777, RequestID: "client:" + i.ClientID, ExpectedUsageCost: &cost, ReviewHold: &service.UsageHoldReview{ID: i.ReservationID, Cause: "pricing_missing", UpstreamID: "up-" + i.ClientID}}
	}
	_, err = billing.Apply(ctx, cmd(a))
	require.NoError(t, err)
	_, err = billing.ApplyBatch(ctx, []*service.UsageBillingCommand{cmd(a), cmd(b)})
	require.NoError(t, err)
	var n int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM billing_balance_reservations WHERE hold_origin->>'key'='777' AND hold_origin->>'route'='/v1/responses' AND review_event->>'request'='client:'||(hold_origin->>'client')`).Scan(&n))
	require.Equal(t, 2, n)
	_, err = db.Exec(`UPDATE ops_billing_intents SET state='committed'`)
	require.NoError(t, err)
	page, err := r.BalanceHoldDetails(ctx, 42, 0)
	require.NoError(t, err)
	require.Equal(t, "pricing_missing", page.Items[0].Diagnosis.Reason)
	require.Equal(t, "admission", page.Items[0].Diagnosis.Source)
	require.Empty(t, page.Items[0].ExceptionSnapshot)
	require.Contains(t, string(page.Items[0].Attempts), "up-cid-one")
	other := cmd(a)
	other.RequestID = "different"
	_, err = billing.Apply(ctx, other)
	require.Error(t, err)
	assertProtectedBalanceState(t, db, "1", "0.55", 2, 2)
}

func TestHoldUnsettledHTTPNoOpsAndStatementVetoPostgres(t *testing.T) {
	db := recoveryFixture(t)
	svc := newProtectedBalanceService(t, db, nil)
	ctx := context.WithValue(t.Context(), ctxkey.RequestID, "gateway")
	ctx = context.WithValue(ctx, ctxkey.ClientRequestID, "client-hidden")
	ctx = service.WithHoldOrigin(service.WithHoldAPIKey(ctx, 777), "sample-model", "/v1/responses")
	hold, err := svc.ReserveInflight(ctx, &service.User{ID: 42}, nil, nil, .2)
	require.NoError(t, err)
	service.MarkInflightBalanceDispatched(service.WithInflightReservation(ctx, hold))
	hold.ObserveHTTPReturn(502, []*service.OpsUpstreamErrorEvent{{AccountID: 55, UpstreamRequestID: "try-1", UpstreamStatusCode: 502, UpstreamResponseBody: "private body"}})
	hold.HandlerDone()
	var raw string
	require.NoError(t, db.QueryRow(`SELECT hold_origin::text FROM billing_balance_reservations WHERE user_id=42`).Scan(&raw))
	require.NotContains(t, raw, "private body")
	require.Contains(t, raw, "try-1")
	_, err = db.Exec(`UPDATE billing_balance_reservations SET created_at=now()-interval '3 days', hold_origin=jsonb_set(hold_origin,'{terminal,at}',to_jsonb(now()-interval '2 days'))`)
	require.NoError(t, err)
	r := &userRepository{sql: db}
	p, err := r.BalanceHoldDetails(ctx, 42, 0)
	require.NoError(t, err)
	row := p.Items[0]
	require.Equal(t, "orphan", row.ExceptionKind)
	require.Equal(t, "admission", row.Diagnosis.Source)
	require.Equal(t, 502, row.Diagnosis.WireStatus)
	require.Contains(t, string(row.Attempts), "try-1")
	health, _, err := r.SampleHoldPatrol(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 1, health.UnresolvedDay)
	_, err = db.Exec(`INSERT INTO billing_hold_provider_evidence(account_id,upstream_request_id,verdict,evidence_ref) VALUES('55','try-1','billed','provider-1')`)
	require.NoError(t, err)
	_, err = r.WaiveBalanceHolds(ctx, 7, 42, exceptionRequest(row))
	require.Error(t, err)
	p, err = r.BalanceHoldDetails(ctx, 42, 0)
	require.NoError(t, err)
	require.Empty(t, p.Items[0].ExceptionSnapshot)
	require.Equal(t, "provider_billed", p.Items[0].ProviderCheck)
	assertProtectedBalanceState(t, db, "1", "0.2", 1, 0)
}

func TestHoldConcurrentOrphanExceptionPostgres(t *testing.T) {
	r, db := batchFixture(t)
	ctx := t.Context()
	_, err := db.Exec(`UPDATE billing_balance_reservations SET gateway_request_id='legacy-'||gateway_request_id,created_at=now()-interval '2 days' WHERE user_id=42`)
	require.NoError(t, err)
	p, err := r.BalanceHoldDetails(ctx, 42, 0)
	require.NoError(t, err)
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() { _, err := r.WaiveBalanceHolds(ctx, 7, 42, exceptionRequest(p.Items[0])); results <- err })
	}
	wg.Wait()
	require.NotEqual(t, <-results == nil, <-results == nil)
	assertProtectedBalanceState(t, db, "1", "0.2", 1, 0)
	h, err := r.ListHoldWaivers(ctx, 42, 0)
	require.NoError(t, err)
	require.Len(t, h, 1)
	p, err = r.BalanceHoldDetails(ctx, 42, 0)
	require.NoError(t, err)
	second := exceptionRequest(p.Items[0])
	second.RiskReference = h[0].RiskReference
	_, err = r.WaiveBalanceHolds(ctx, 7, 42, second)
	require.Error(t, err)
	assertProtectedBalanceState(t, db, "1", "0.2", 1, 0)
}

// End-to-end with no Ops log. Neither a zero observation nor its dedup row
// alone suffices; losing a projection must not turn it into an orphan.
func TestHoldZeroReceiptWithoutOpsPostgres(t *testing.T) {
	db := recoveryFixture(t)
	r := &userRepository{sql: db}
	ctx := t.Context()
	item := service.DurableBalanceBatchItem{APIKeyID: 777, ClientID: "bound-client", Model: "sample", Route: "/v1/responses", GatewayRequestID: "bound-gateway", ReservationID: uuid.NewString(), Amount: decimal.RequireFromString("0.52")}
	accepted, err := r.ReserveDurableBalanceItem(ctx, 42, item, decimal.Zero, false)
	require.NoError(t, err)
	require.True(t, accepted)
	cost := 0.0
	cmd := &service.UsageBillingCommand{UserID: 42, APIKeyID: 777, AccountID: 55, RequestID: "client:bound-client", ExpectedUsageCost: &cost, ReviewHold: &service.UsageHoldReview{ID: item.ReservationID, Cause: "zero_usage", UpstreamID: "direct-1"}}
	_, err = NewUsageBillingRepository(nil, db).Apply(ctx, cmd)
	require.NoError(t, err)
	_, err = db.Exec(`UPDATE billing_balance_reservations SET created_at=now()-interval '3 days',review_event=jsonb_set(review_event,'{at}',to_jsonb(now()-interval '2 days'));
        UPDATE usage_billing_dedup SET created_at=now()-interval '2 days';
        UPDATE ops_billing_intents SET state='committed',created_at=now()-interval '2 days'`)
	require.NoError(t, err)
	read := func() service.BalanceHoldReview {
		t.Helper()
		page, err := r.BalanceHoldDetails(ctx, 42, 0)
		require.NoError(t, err)
		require.Len(t, page.Items, 1)
		return page.Items[0]
	}
	row := read()
	require.Equal(t, "billing_incomplete", row.Diagnosis.Reason)
	require.Empty(t, row.ExceptionSnapshot)
	_, err = db.Exec(`INSERT INTO usage_logs(user_id,api_key_id,request_id,model,actual_cost,total_cost,rate_multiplier,input_tokens,output_tokens,cache_creation_tokens,cache_read_tokens,image_input_tokens,image_output_tokens,image_count,video_count,account_id,upstream_request_id)
    VALUES(42,777,'client:bound-client','sample',0,0,.27,0,0,0,0,0,0,0,0,55,'direct-1')`)
	require.NoError(t, err)
	row = read()
	require.Equal(t, "zero_usage", row.Diagnosis.Reason)
	require.Equal(t, "exception_young", row.Diagnosis.Barrier)
	require.Empty(t, row.ExceptionSnapshot)
	_, err = db.Exec(`UPDATE usage_logs SET created_at=now()-interval '2 days'`)
	require.NoError(t, err)
	row = read()
	require.Equal(t, "zero_usage", row.ExceptionKind)
	require.Zero(t, row.ErrorID)
	require.False(t, row.Reviewable)
	sample, _, err := r.SampleHoldPatrol(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 1, sample.MarkedReview)
	_, err = r.WaiveBalanceHolds(ctx, 7, 42, exceptionRequest(row))
	require.NoError(t, err)
	assertProtectedBalanceState(t, db, "1", "0", 0, 1)
	var n int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM billing_hold_release_links WHERE account_id='55' AND upstream_request_id='direct-1' AND source='platform_waiver'`).Scan(&n))
	require.Equal(t, 1, n)
}
