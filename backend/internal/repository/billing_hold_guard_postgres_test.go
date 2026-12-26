package repository

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestHoldFinancialFencesPostgres(t *testing.T) {
	t.Run("direct_failed_intent", func(t *testing.T) {
		r, db := batchFixture(t)
		ctx := t.Context()
		_, err := db.Exec(`UPDATE billing_balance_reservations SET created_at=now()-interval '3 days' WHERE user_id=43`)
		require.NoError(t, err)
		p, err := r.BalanceHoldDetails(ctx, 43, 0)
		require.NoError(t, err)
		o := p.Items[1]
		require.Equal(t, "unknown", o.GatewayRequestID)
		cmd := &service.UsageBillingCommand{UserID: 43, APIKeyID: 778, RequestID: "client:original-no-log", BalanceCost: .08, APIKeyQuotaCost: .08, BalanceReservationID: o.ReservationID}
		_, err = NewUsageBillingRepository(nil, db).Apply(ctx, cmd)
		require.Error(t, err)
		var state string
		require.NoError(t, db.QueryRow(`SELECT state FROM ops_billing_intents WHERE user_id=43 AND payload->>'BalanceReservationID'=$1`, o.ReservationID).Scan(&state))
		require.Equal(t, "failed", state)
		p, err = r.BalanceHoldDetails(ctx, 43, 0)
		require.NoError(t, err)
		after := p.Items[1]
		require.NotEmpty(t, o.ExceptionSnapshot)
		_, err = r.WaiveBalanceHolds(ctx, 7, 43, exceptionRequest(o))
		require.Error(t, err)
		require.Equal(t, "billing_evidence", after.Disposition)
		require.Equal(t, "billing_failed", after.Diagnosis.Reason)
		require.Empty(t, after.ExceptionSnapshot, "direct billing intent must veto an exception")
	})
	t.Run("retained_billed_statement", func(t *testing.T) {
		r, db := batchFixture(t)
		ctx := t.Context()
		_, err := db.Exec(`UPDATE billing_balance_reservations SET created_at=now()-interval '3 days' WHERE user_id=42;UPDATE ops_error_logs SET created_at=now()-interval '2 days' WHERE user_id=42;INSERT INTO billing_hold_provider_evidence(account_id,upstream_request_id,verdict,evidence_ref) VALUES('55','try-1','billed','bill-1')`)
		require.NoError(t, err)
		p, err := r.BalanceHoldDetails(ctx, 42, 0)
		require.NoError(t, err)
		require.Equal(t, "provider_billed", p.Items[0].ProviderCheck)
		require.Empty(t, p.Items[0].ExceptionSnapshot)
		_, err = db.Exec(`DELETE FROM ops_error_logs WHERE request_id='first'`)
		require.NoError(t, err)
		p, err = r.BalanceHoldDetails(ctx, 42, 0)
		require.NoError(t, err)
		after := p.Items[0]
		require.Equal(t, "provider_billed", after.ProviderCheck)
		require.Empty(t, after.WaiverSnapshot)
		require.False(t, after.Reviewable)
		require.Empty(t, after.ExceptionSnapshot, "losing logs must not undo billed veto")
	})
	t.Run("duplicate_across_sources", func(t *testing.T) {
		r, db := batchFixture(t)
		ctx := t.Context()
		_, err := db.Exec(`UPDATE billing_balance_reservations SET created_at=now()-interval '3 days' WHERE user_id=42;UPDATE ops_error_logs SET created_at=now()-interval '2 days' WHERE user_id=42;UPDATE billing_balance_reservations SET gateway_request_id='other',hold_origin='{"client":"c1","key":777,"route":"/v1/messages"}' WHERE gateway_request_id='second'`)
		require.NoError(t, err)
		p, err := r.BalanceHoldDetails(ctx, 42, 0)
		require.NoError(t, err)
		a, b := p.Items[0], p.Items[1]
		require.Equal(t, "correlation_conflict", a.Diagnosis.Reason)
		require.Equal(t, "correlation_conflict", b.Diagnosis.Reason)
		require.Empty(t, b.ExceptionSnapshot)
		require.False(t, a.Reviewable, "same client on a sibling must block both")
	})
	t.Run("late_same_billing_key_without_reservation_id", func(t *testing.T) {
		r, db := batchFixture(t)
		ctx := t.Context()
		_, err := db.Exec(`UPDATE billing_balance_reservations SET created_at=now()-interval '3 days',hold_origin='{"client":"lateclient","key":778,"route":"/v1/responses"}' WHERE gateway_request_id='unknown'`)
		require.NoError(t, err)
		p, err := r.BalanceHoldDetails(ctx, 43, 0)
		require.NoError(t, err)
		o := p.Items[1]
		require.Equal(t, "orphan", o.ExceptionKind)
		_, err = r.WaiveBalanceHolds(ctx, 7, 43, exceptionRequest(o))
		require.NoError(t, err)
		_, err = NewUsageBillingRepository(nil, db).Apply(ctx, &service.UsageBillingCommand{UserID: 43, APIKeyID: 778, RequestID: "client:lateclient", BalanceCost: .08})
		require.ErrorContains(t, err, "settlement blocked by platform waiver")
		batch := &usageBillingRepository{db: db}
		_, err = batch.ApplyBatch(ctx, []*service.UsageBillingCommand{{UserID: 43, APIKeyID: 778, RequestID: "client:lateclient", BalanceCost: .08}, {UserID: 43, APIKeyID: 778, RequestID: "unrelated", BalanceCost: .05}})
		require.ErrorContains(t, err, "settlement blocked by platform waiver")
		s, err := r.GetBalanceReservationSummary(ctx, 43)
		require.NoError(t, err)
		require.Equal(t, "1.00000000", s.Balance)
		_, err = batch.Apply(ctx, &service.UsageBillingCommand{UserID: 43, APIKeyID: 778, RequestID: "unrelated", BalanceCost: .05})
		require.NoError(t, err)
		_, err = batch.Apply(ctx, &service.UsageBillingCommand{UserID: 43, APIKeyID: 779, RequestID: "client:lateclient", BalanceCost: .08})
		require.NoError(t, err)
		s, err = r.GetBalanceReservationSummary(ctx, 43)
		require.NoError(t, err)
		require.Equal(t, "0.87000000", s.Balance)
	})
}

func TestHoldEvidenceRacePostgres(t *testing.T) {
	for _, behind := range []bool{false, true} {
		name := "before_recheck_control"
		if behind {
			name = "between_recheck_and_release"
		}
		t.Run(name, func(t *testing.T) {
			r, db := batchFixture(t)
			ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
			defer cancel()
			_, err := db.Exec(`UPDATE billing_balance_reservations SET created_at=now()-interval '3 days',hold_origin='{"client":"bound","key":778,"route":"/v1/responses"}' WHERE gateway_request_id='unknown'`)
			require.NoError(t, err)
			p, err := r.BalanceHoldDetails(ctx, 43, 0)
			require.NoError(t, err)
			o := p.Items[1]
			require.Equal(t, "orphan", o.ExceptionKind)
			add := func() {
				_, err := db.ExecContext(ctx, `INSERT INTO ops_billing_intents(user_id,api_key_id,request_id,request_fingerprint,operation,state,payload) VALUES(43,778,'client:bound','p','usage','pending',jsonb_build_object('BalanceReservationID',$1::text))`, o.ReservationID)
				require.NoError(t, err)
			}
			if !behind {
				add()
			}
			lock, err := db.BeginTx(ctx, nil)
			require.NoError(t, err)
			defer lock.Rollback()
			if behind {
				_, err = lock.ExecContext(ctx, `LOCK TABLE billing_hold_waivers IN SHARE MODE`)
				require.NoError(t, err)
			}
			done := make(chan error, 1)
			go func() { _, e := r.WaiveBalanceHolds(ctx, 7, 43, exceptionRequest(o)); done <- e }()
			if behind {
				require.Eventually(t, func() bool {
					var n int
					e := db.QueryRowContext(ctx, `SELECT count(*) FROM pg_locks WHERE relation='billing_hold_waivers'::regclass AND NOT granted AND mode='RowExclusiveLock'`).Scan(&n)
					return e == nil && n > 0
				}, 4*time.Second, 10*time.Millisecond)
				add()
			}
			require.NoError(t, lock.Commit())
			e := <-done
			var n int
			require.NoError(t, db.QueryRow(`SELECT count(*) FROM billing_balance_reservations WHERE reservation_id=$1`, o.ReservationID).Scan(&n))
			require.Error(t, e)
			history, err := r.ListHoldWaivers(ctx, 43, 0)
			require.NoError(t, err)
			require.Empty(t, history)
			require.Equal(t, 1, n, "pending bill must retain a hold")
		})
	}
}

func TestHoldMissingAndRetiredEvidenceAreDifferentPostgres(t *testing.T) {
	for _, op := range []string{"DELETE FROM ops_error_logs WHERE user_id=43", "TRUNCATE ops_error_logs", "DELETE FROM ops_system_logs", "TRUNCATE ops_system_logs"} {
		t.Run(op, func(t *testing.T) {
			r, db := batchFixture(t)
			ctx := t.Context()
			_, err := db.Exec(`UPDATE billing_balance_reservations SET created_at=now()-interval '3 days' WHERE user_id=43`)
			require.NoError(t, err)
			p, err := r.BalanceHoldDetails(ctx, 43, 0)
			require.NoError(t, err)
			o := p.Items[1]
			require.NotEmpty(t, o.ExceptionSnapshot)
			_, err = db.Exec(`INSERT INTO ops_error_logs(user_id,api_key_id,request_id,status_code) VALUES(43,778,'unknown',200); INSERT INTO ops_system_logs VALUES('unknown',43,'trace-2',778)`)
			require.NoError(t, err)
			_, err = r.WaiveBalanceHolds(ctx, 7, 43, exceptionRequest(o))
			require.Error(t, err)
			_, err = db.Exec(op)
			require.NoError(t, err)
			p, err = r.BalanceHoldDetails(ctx, 43, 0)
			require.NoError(t, err)
			after := p.Items[1]
			require.Empty(t, after.ExceptionSnapshot)
			require.Equal(t, "retained_evidence", after.Diagnosis.Reason)
			_, err = r.WaiveBalanceHolds(ctx, 7, 43, exceptionRequest(o))
			require.Error(t, err)
		})
	}
}

func TestHoldProofRechecksDirectIdentityPostgres(t *testing.T) {
	for _, field := range []string{"BalanceReservationID", "ReviewHold"} {
		t.Run(field, func(t *testing.T) {
			r, db := batchFixture(t)
			ctx := t.Context()
			ids := []string{peerHoldID}
			require.NoError(t, r.saveReleaseProof(ctx, 42, ids, "never_sent"))
			_, err := db.Exec(`INSERT INTO ops_billing_intents(user_id,api_key_id,request_id,request_fingerprint,operation,state,payload)
              VALUES(42,777,'forced:other','test','usage','pending',CASE WHEN $1::text='ReviewHold' THEN jsonb_build_object('ReviewHold',jsonb_build_object('id',$2::text)) ELSE jsonb_build_object('BalanceReservationID',$2::text) END)`, field, peerHoldID)
			require.NoError(t, err)
			require.NoError(t, r.RecoverBalanceHolds(ctx))
			var reason string
			require.NoError(t, db.QueryRow(`SELECT conflict_reason FROM billing_balance_release_proofs WHERE reservation_id=$1`, peerHoldID).Scan(&reason))
			require.Equal(t, "billing_evidence", reason)
			assertProtectedBalanceState(t, db, "1", "0.50000001", 2, 0)
		})
	}
}

func TestHoldInProgressWriterPreventsReleasePostgres(t *testing.T) {
	r, db := batchFixture(t)
	ctx := t.Context()
	w := walletWaiver(t, r, 42)
	tx, err := db.Begin()
	require.NoError(t, err)
	defer tx.Rollback()
	_, err = tx.Exec(`INSERT INTO ops_billing_intents(user_id,api_key_id,request_id,request_fingerprint,operation,payload) VALUES(42,777,'client:c1','busy','usage','{}')`)
	require.NoError(t, err)
	_, err = r.WaiveBalanceHolds(ctx, 7, 42, w)
	require.Error(t, err)
	assertProtectedBalanceState(t, db, "1", "0.50000001", 2, 0)
	// A writer on wallet 42 must not stall reviews on wallet 43.
	_, err = r.WaiveBalanceHolds(ctx, 7, 43, walletWaiver(t, r, 43))
	require.NoError(t, err)
	require.NoError(t, tx.Rollback())
	_, err = r.WaiveBalanceHolds(ctx, 7, 42, w)
	require.NoError(t, err)
}

func TestHoldAdmissionMaintenancePostgres(t *testing.T) {
	r, db := batchFixture(t)
	ctx := t.Context()
	peer := &userRepository{sql: db}
	lease := uuid.New()
	state, err := HoldMaintenance(ctx, db, 42, "pause", lease)
	require.NoError(t, err)
	require.Equal(t, lease.String(), state.Lease)
	require.EqualValues(t, 2, state.Holds)
	_, err = HoldMaintenance(ctx, db, 42, "pause", uuid.New())
	require.Error(t, err)
	_, err = HoldMaintenance(ctx, db, 42, "resume", uuid.New())
	require.Error(t, err)
	status, err := HoldMaintenance(ctx, db, 42, "status", uuid.Nil)
	require.NoError(t, err)
	require.Equal(t, lease.String(), status.Lease)
	item := service.DurableBalanceBatchItem{APIKeyID: 777, ClientID: "maintenance", GatewayRequestID: "maintenance", ReservationID: uuid.NewString(), Amount: decimal.RequireFromString("0.1")}
	ok, err := peer.ReserveDurableBalanceItem(ctx, 42, item, decimal.Zero, false)
	require.False(t, ok)
	require.ErrorIs(t, err, service.ErrBillingAdmissionBusy)
	_, err = peer.ReserveDurableBalanceBatch(ctx, 42, decimal.Zero, []service.DurableBalanceBatchItem{item})
	require.ErrorIs(t, err, service.ErrBillingAdmissionBusy)
	assertProtectedBalanceState(t, db, "1", "0.50000001", 2, 0)
	ok, err = peer.ReserveDurableBalanceItem(ctx, 43, item, decimal.Zero, false)
	require.NoError(t, err)
	require.True(t, ok)
	_, err = r.WaiveBalanceHolds(ctx, 7, 42, walletWaiver(t, r, 42))
	require.NoError(t, err)
	status, err = HoldMaintenance(ctx, db, 42, "resume", lease)
	require.NoError(t, err)
	require.Empty(t, status.Lease)
	item.ReservationID = uuid.NewString()
	ok, err = peer.ReserveDurableBalanceItem(ctx, 42, item, decimal.Zero, false)
	require.NoError(t, err)
	require.True(t, ok)
	_, err = HoldMaintenance(ctx, db, 42, "pause", uuid.New())
	require.NoError(t, err)
	_, err = db.Exec(`UPDATE billing_hold_maintenance SET started_at=now()-interval '20 minutes', expires_at=now()-interval '5 minutes' WHERE resumed_at IS NULL`)
	require.NoError(t, err)
	item.ReservationID = uuid.NewString()
	items, err := peer.ReserveDurableBalanceBatch(ctx, 42, decimal.Zero, []service.DurableBalanceBatchItem{item})
	require.NoError(t, err)
	require.Equal(t, service.DurableBalanceBatchAdmitted, items[0])
}

// Explicit benchmark only. Exercise reverse UUID probes with one million
// synthetic evidence rows and a full 100-hold page, without raw user content.
func BenchmarkHoldEvidencePagePostgres(b *testing.B) {
	db := recoveryFixture(b)
	ctx := b.Context()
	r := &userRepository{sql: db}
	_, err := db.ExecContext(ctx, `INSERT INTO billing_balance_reservation_totals VALUES(42,1);
       INSERT INTO billing_balance_reservations(user_id,reservation_id,amount_usd,gateway_request_id,created_at,hold_origin)
       SELECT 42,gen_random_uuid(),0.01,'gw-'||i,now()-interval '2 days',jsonb_build_object('key',777,'client','cid-'||i)
       FROM generate_series(1,100) i;
       INSERT INTO ops_billing_intents(user_id,api_key_id,request_id,request_fingerprint,operation,state,payload)
       SELECT 42,777,'unrelated-'||i,'fp','usage','committed',jsonb_build_object('BalanceReservationID',gen_random_uuid()) FROM generate_series(1,250000) i;
       INSERT INTO usage_billing_dedup(request_id,api_key_id,request_fingerprint,observation_user_id)
       SELECT 'unrelated-'||i,777,'fp',42 FROM generate_series(1,250000) i;
       INSERT INTO usage_billing_dedup_archive(request_id,api_key_id,request_fingerprint,observation_user_id)
       SELECT 'archive-'||i,777,'fp',42 FROM generate_series(1,250000) i;
       INSERT INTO usage_logs(user_id,request_id,api_key_id,actual_cost) SELECT 42,'unrelated-'||i,777,0.1 FROM generate_series(1,250000) i;
       CREATE INDEX fixture_usage_upstream ON usage_logs(upstream_request_id) WHERE upstream_request_id IS NOT NULL;
       INSERT INTO ops_billing_intents(user_id,api_key_id,request_id,request_fingerprint,operation,state,payload)
       SELECT 42,777,'direct-uuid','fp','usage','pending',jsonb_build_object('BalanceReservationID',reservation_id) FROM billing_balance_reservations WHERE gateway_request_id='gw-7';`)
	require.NoError(b, err)
	ddl, err := migrations.FS.ReadFile("328_hold_identity_indexes_notx.sql")
	require.NoError(b, err)
	for _, stmt := range splitSQLStatements(string(ddl)) {
		_, err = db.ExecContext(ctx, stmt)
		require.NoError(b, err)
	}
	_, err = db.ExecContext(ctx, `ANALYZE billing_balance_reservations; ANALYZE ops_billing_intents; ANALYZE usage_billing_dedup; ANALYZE usage_billing_dedup_archive; ANALYZE usage_logs;`)
	require.NoError(b, err)
	b.ResetTimer()
	for b.Loop() {
		run, cancel := context.WithTimeout(ctx, 10*time.Second)
		scan, err := r.ScanHoldBatch(run, 7, service.HoldCursor{WalletID: 42})
		cancel()
		require.NoError(b, err)
		require.Len(b, scan.Items, 100)
		var protected int
		for _, row := range scan.Items {
			if row.ExceptionSnapshot == "" {
				protected++
				require.Equal(b, "gw-7", row.GatewayRequestID)
			}
		}
		require.Equal(b, 1, protected)
	}
}

// Make a writer start after the final recheck but before audit COMMIT. Its
// INSERT snapshot predates the receipt, so the lookup after waiting for the
// shared lock must see a new snapshot. No sleeps or wall-clock ordering.
func TestHoldLateClaimWhileWaiverCommitsPostgres(t *testing.T) {
	r, db := batchFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	_, err := db.Exec(`UPDATE billing_balance_reservations SET created_at=now()-interval '3 days',hold_origin='{"client":"reserved-id","key":778}' WHERE gateway_request_id='unknown'`)
	require.NoError(t, err)
	p, err := r.BalanceHoldDetails(ctx, 43, 0)
	require.NoError(t, err)
	w := exceptionRequest(p.Items[1])
	require.True(t, w.Valid())
	barrier, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer barrier.Rollback()
	_, err = barrier.ExecContext(ctx, `LOCK TABLE billing_balance_review_audit IN SHARE MODE`)
	require.NoError(t, err)
	waived := make(chan error, 1)
	go func() { _, err := r.WaiveBalanceHolds(ctx, 7, 43, w); waived <- err }()
	wait := func(query string) {
		t.Helper()
		require.Eventually(t, func() bool { var ok bool; return db.QueryRowContext(ctx, query).Scan(&ok) == nil && ok }, 3*time.Second, 10*time.Millisecond)
	}
	wait(`SELECT EXISTS (SELECT 1 FROM pg_locks WHERE relation='billing_balance_review_audit'::regclass AND NOT granted AND mode='RowExclusiveLock')`)
	settled := make(chan error, 1)
	go func() {
		_, err := (&usageBillingRepository{db: db}).Apply(ctx, &service.UsageBillingCommand{UserID: 43, APIKeyID: 778, RequestID: "client:reserved-id", BalanceCost: .07})
		settled <- err
	}()
	wait(`SELECT EXISTS (SELECT 1 FROM pg_locks l JOIN pg_locks d USING(pid) WHERE l.locktype='advisory' AND NOT l.granted AND d.relation='usage_billing_dedup'::regclass)`)
	require.NoError(t, barrier.Commit())
	require.NoError(t, <-waived)
	require.ErrorContains(t, <-settled, "settlement blocked by platform waiver")
	status, err := r.GetBalanceReservationSummary(ctx, 43)
	require.NoError(t, err)
	require.Equal(t, "1.00000000", status.Balance)
	require.Equal(t, "0.30000000", status.Reserved)
	var n int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM usage_billing_dedup`).Scan(&n))
	require.Zero(t, n)
}

func TestHoldDroppedAttemptsNeverFallbackToWaiverPostgres(t *testing.T) {
	r, db := batchFixture(t)
	ctx := t.Context()
	previous := walletWaiver(t, r, 42)
	_, err := db.Exec(`UPDATE ops_error_logs SET upstream_errors=jsonb_set(upstream_errors,'{0,dropped_earlier_attempts}','1') WHERE request_id='first'`)
	require.NoError(t, err)
	page, err := r.BalanceHoldDetails(ctx, 42, 0)
	require.NoError(t, err)
	row := page.Items[0]
	require.Empty(t, row.WaiverSnapshot)
	require.Empty(t, row.ExceptionSnapshot)
	require.False(t, row.Reviewable)
	_, err = r.WaiveBalanceHolds(ctx, 7, 42, previous)
	require.Error(t, err)
	assertProtectedBalanceState(t, db, "1", "0.50000001", 2, 0)
}
