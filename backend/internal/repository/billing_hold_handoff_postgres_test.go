package repository

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

// Simulate the task ownership lifecycle of wrapUsageRecordTaskContext. The
// task returns without a claim, intent, usage log, or queued settlement.
func TestHoldUnconfirmedHandoffPostgres(t *testing.T) {
	for _, c := range []struct {
		name         string
		handoff      bool
		status       int
		priorFailure bool
	}{
		{"200_baseline", false, 200, false}, {"200_handoff", true, 200, false}, {"200_handoff_prior_retry", true, 200, true}, {"502_handoff", true, 502, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			db := recoveryFixture(t)
			svc := newProtectedBalanceService(t, db, nil)
			ctx := context.WithValue(t.Context(), ctxkey.RequestID, "gw-case")
			ctx = context.WithValue(ctx, ctxkey.ClientRequestID, "client-case")
			ctx = service.WithHoldOrigin(service.WithHoldAPIKey(ctx, 777), "model", "/v1/responses")
			h, err := svc.ReserveInflight(ctx, &service.User{ID: 42}, nil, nil, .2)
			require.NoError(t, err)
			parent := service.WithInflightReservation(ctx, h)
			service.MarkInflightBalanceDispatched(parent)
			finish := func() {}
			if c.handoff {
				finish = h.Acquire()
				_ = service.CopyUsageBalanceReservation(parent, context.Background())
			}
			var attempts []*service.OpsUpstreamErrorEvent
			if c.priorFailure {
				attempts = []*service.OpsUpstreamErrorEvent{{AccountID: 55, UpstreamStatusCode: 502, UpstreamRequestID: "try-1"}}
			}
			h.ObserveHTTPReturn(c.status, attempts)
			h.HandlerDone()
			finish()
			var saved bool
			require.NoError(t, db.QueryRow(`SELECT hold_origin ? 'terminal' FROM billing_balance_reservations WHERE user_id=42`).Scan(&saved))
			_, err = db.Exec(`UPDATE billing_balance_reservations SET created_at=now()-interval '3 days',hold_origin=CASE WHEN hold_origin ? 'terminal' THEN jsonb_set(hold_origin,'{terminal,at}',to_jsonb(now()-interval '2 days')) ELSE hold_origin END`)
			require.NoError(t, err)
			r := &userRepository{sql: db}
			page, err := r.BalanceHoldDetails(ctx, 42, 0)
			require.NoError(t, err)
			require.Len(t, page.Items, 1)
			row := page.Items[0]
			waived := false
			if row.ExceptionSnapshot != "" {
				_, err = r.WaiveBalanceHolds(ctx, 7, 42, exceptionRequest(row))
				waived = err == nil
			}
			s, err := r.GetBalanceReservationSummary(ctx, 42)
			require.NoError(t, err)
			t.Logf("status=%d handoff=%v terminal_saved=%v reason=%s barrier=%s kind=%s waiverAccepted=%v balance=%s reserved=%s", c.status, c.handoff, saved, row.Diagnosis.Reason, row.Diagnosis.Barrier, row.ExceptionKind, waived, s.Balance, s.Reserved)
			require.True(t, saved)
			require.False(t, waived)
			require.Equal(t, "0.20000000", s.Reserved)
			requireHoldBlocked(t, row)
		})
	}
}

func TestHoldLateUsageLinkPostgres(t *testing.T) {
	for _, first := range []bool{false, true} {
		name := "link_before_delete"
		if first {
			name = "link_after_delete_before_commit"
		}
		t.Run(name, func(t *testing.T) {
			r, db := batchFixture(t)
			ctx := t.Context()
			_, err := db.Exec(`UPDATE billing_balance_reservations SET created_at=now()-interval '4 days' WHERE gateway_request_id='unknown';
   INSERT INTO usage_logs(user_id,api_key_id,request_id,input_tokens,actual_cost,total_cost,created_at) VALUES(43,778,'client:late-link',23,0.08,0.08,now()-interval '3 days')`)
			require.NoError(t, err)
			link := func() {
				_, e := db.Exec(`INSERT INTO ops_system_logs(user_id,api_key_id,request_id,client_request_id) VALUES(43,778,'unknown','late-link')`)
				require.NoError(t, e)
			}
			if !first {
				link()
			}
			tx, err := db.BeginTx(ctx, nil)
			require.NoError(t, err)
			defer tx.Rollback()
			_, err = tx.Exec(`DELETE FROM usage_logs WHERE request_id='client:late-link'`)
			require.NoError(t, err)
			if first {
				link()
			}
			read := func() service.BalanceHoldReview {
				v, e := r.BalanceHoldDetails(ctx, 43, 0)
				require.NoError(t, e)
				require.Len(t, v.Items, 2)
				return v.Items[1]
			}
			before := read()
			require.Equal(t, "usage_without_charge", before.Diagnosis.Reason)
			requireHoldBlocked(t, before)
			require.NoError(t, tx.Commit())
			after := read()
			waived := false
			if after.ExceptionSnapshot != "" {
				_, err = r.WaiveBalanceHolds(ctx, 7, 43, exceptionRequest(after))
				waived = err == nil
			}
			var markers int
			require.NoError(t, db.QueryRow(`SELECT count(*) FROM billing_hold_retained_evidence WHERE source='usage_logs'`).Scan(&markers))
			s, err := r.GetBalanceReservationSummary(ctx, 43)
			require.NoError(t, err)
			t.Logf("before=%s after=%s markers=%d kind=%s waiverAccepted=%t balance=%s reserved=%s", before.Diagnosis.Reason, after.Diagnosis.Reason, markers, after.ExceptionKind, waived, s.Balance, s.Reserved)
			require.False(t, waived)
			require.Equal(t, "retained_evidence", after.Diagnosis.Reason)
			require.Equal(t, "0.40000000", s.Reserved)
			requireHoldBlocked(t, after)
		})
	}
}

func TestHoldOpsRestrictedRolePostgres(t *testing.T) {
	db := recoveryFixture(t)
	db.SetMaxOpenConns(1)
	ctx := t.Context()
	var schema string
	require.NoError(t, db.QueryRow(`select current_schema()`).Scan(&schema))
	role := fmt.Sprintf("opsdiag_%d", time.Now().UnixNano())
	// Grant only log SELECT + DELETE and the privileges needed by 334's
	// evidence writer. In particular there is no UPDATE on either log.
	_, err := db.Exec(`CREATE ROLE ` + role + ` NOLOGIN`)
	require.NoError(t, err)
	defer func() {
		_, e := db.Exec(`RESET ROLE; REVOKE ALL ON SCHEMA ` + schema + ` FROM ` + role + `; REVOKE ALL ON ALL TABLES IN SCHEMA ` + schema + ` FROM ` + role + `; REVOKE UPDATE(gateway_request_id) ON billing_balance_reservations FROM ` + role + `; DROP ROLE ` + role)
		require.NoError(t, e)
	}()
	_, err = db.Exec(`GRANT USAGE ON SCHEMA ` + schema + ` TO ` + role + `;
        GRANT SELECT ON ALL TABLES IN SCHEMA ` + schema + ` TO ` + role + `;
        GRANT UPDATE(gateway_request_id) ON billing_balance_reservations TO ` + role + `;
        GRANT INSERT ON billing_hold_retained_evidence TO ` + role + `;
        GRANT DELETE ON ops_system_logs TO ` + role + `;
        INSERT INTO billing_balance_reservation_totals VALUES(43,0.2);
        INSERT INTO billing_balance_reservations(user_id,reservation_id,amount_usd,gateway_request_id) VALUES(43,gen_random_uuid(),0.2,'unknown');
        INSERT INTO ops_system_logs(user_id,api_key_id,request_id,client_request_id) VALUES(43,778,'unknown','x1'),(43,778,'untouched','x2');SET ROLE ` + role)
	require.NoError(t, err)
	f := &service.OpsSystemLogCleanupFilter{RequestID: "unknown"}
	repo := &opsRepository{db: db}
	n, err := repo.DeleteSystemLogs(ctx, f)
	require.NoError(t, err)
	require.EqualValues(t, 1, n)
	var remaining, markers int
	require.NoError(t, db.QueryRow(`SELECT (SELECT count(*) FROM ops_system_logs WHERE request_id='untouched'),(SELECT count(*) FROM billing_hold_retained_evidence WHERE source='ops_system_logs')`).Scan(&remaining, &markers))
	require.Equal(t, 1, remaining)
	require.Equal(t, 1, markers)
}

// The same interleaving with primary migrations and a pre-existing, still
// pending legacy proof. No real upstream, operator credentials, or money.
func TestHoldLateUsageFullSchemaPostgres(t *testing.T) {
	db := newMonitoringMigrationDB(t)
	ctx := t.Context()
	require.NoError(t, ApplyMigrations(ctx, db))
	_, err := db.ExecContext(ctx, `INSERT INTO users(id,email,password_hash,balance) VALUES(42,'fixture@example.test','fixture',1),(43,'control@example.test','fixture',1);
 INSERT INTO accounts(id,name,platform,type) VALUES(60,'fixture','openai','apikey');
 INSERT INTO api_keys(id,user_id,key,name) VALUES(15,42,'fixture-only','fixture');
 INSERT INTO billing_balance_reservation_totals(user_id,reserved_usd) VALUES(42,0.6);
 INSERT INTO billing_balance_reservations(user_id,reservation_id,amount_usd,gateway_request_id,created_at)
 VALUES(42,gen_random_uuid(),0.3,'manual',now()-interval '5 days'),(42,gen_random_uuid(),0.2,'automatic',now()-interval '5 days'),(42,gen_random_uuid(),0.1,'control',now()-interval '5 days');
 INSERT INTO usage_logs(user_id,api_key_id,account_id,model,request_id,input_tokens,actual_cost,total_cost,created_at) VALUES
 (42,15,60,'sample','client:manual',200,0.08,0.08,now()-interval '4 days'),(42,15,60,'sample','client:automatic',100,0.04,0.04,now()-interval '4 days'),(42,15,60,'sample','client:control',100,0.04,0.04,now()-interval '4 days');
 SELECT modurelay_record_hold_proofs(42,ARRAY[reservation_id],'never_sent') FROM billing_balance_reservations WHERE gateway_request_id IN ('automatic','control');
 INSERT INTO ops_system_logs(level,message,user_id,api_key_id,request_id,client_request_id) VALUES('info','fixture',42,15,'control','control')`)
	require.NoError(t, err)
	r := &userRepository{sql: db}
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `DELETE FROM usage_logs WHERE user_id=42`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO ops_system_logs(level,message,user_id,api_key_id,request_id,client_request_id) VALUES('info','fixture',42,15,'manual','manual'),('info','fixture',42,15,'automatic','automatic')`)
	require.NoError(t, err)
	page, err := r.BalanceHoldDetails(ctx, 42, 0)
	require.NoError(t, err)
	require.Len(t, page.Items, 3)
	require.Equal(t, "usage_without_charge", page.Items[0].Diagnosis.Reason)
	requireHoldBlocked(t, page.Items[0])
	var veto string
	require.NoError(t, db.QueryRow(`SELECT coalesce(modurelay_hold_objection(42,'automatic','never_sent',NULL),'clear')`).Scan(&veto))
	require.Equal(t, "billing_evidence", veto)
	require.NoError(t, tx.Commit())
	page, err = r.BalanceHoldDetails(ctx, 42, 0)
	require.NoError(t, err)
	require.Len(t, page.Items, 3)
	row := page.Items[0]
	waived := false
	if row.ExceptionSnapshot != "" {
		_, err = r.WaiveBalanceHolds(ctx, 7, 42, exceptionRequest(row))
		waived = err == nil
	}
	require.NoError(t, r.RecoverBalanceHolds(ctx))
	var automatic, control string
	require.NoError(t, db.QueryRow(`SELECT coalesce(conflict_reason,outcome,'pending') FROM billing_balance_release_proofs WHERE gateway_request_id='automatic'`).Scan(&automatic))
	require.NoError(t, db.QueryRow(`SELECT coalesce(conflict_reason,outcome,'pending') FROM billing_balance_release_proofs WHERE gateway_request_id='control'`).Scan(&control))
	summary, err := r.GetBalanceReservationSummary(ctx, 42)
	require.NoError(t, err)
	t.Logf("full: before_auto=%s after_auto=%s control=%s manual=%s waiver=%t balance=%s reserved=%s", veto, automatic, control, row.ExceptionKind, waived, summary.Balance, summary.Reserved)
	require.Equal(t, "incomplete_history", control)
	require.Equal(t, "incomplete_history", automatic)
	require.Equal(t, "0.60000000", summary.Reserved)
	require.Equal(t, "1.00000000", summary.Balance)
	require.False(t, waived)
	requireHoldBlocked(t, row)
}

func TestHoldLateUsageKeyScopePostgres(t *testing.T) {
	r, db := batchFixture(t)
	ctx := t.Context()
	_, err := db.Exec(`UPDATE billing_balance_reservations SET created_at=now()-interval '200 days' WHERE gateway_request_id='unknown';
        INSERT INTO usage_logs(user_id,api_key_id,request_id,upstream_request_id,actual_cost) VALUES(43,778,'client:old-client','prior-attempt',0.08);
        DELETE FROM usage_logs;
        UPDATE billing_hold_retired_usage_keys SET retired_at=now()-interval '100 days';
        INSERT INTO ops_error_logs(user_id,api_key_id,request_id,client_request_id,request_path,status_code,upstream_status_code,error_phase,upstream_errors) VALUES
        (43,778,'unknown','late-client','/v1/messages',502,503,'upstream','[{"account_id":55,"upstream_request_id":"prior-attempt","upstream_status_code":503}]')`)
	require.NoError(t, err)
	read := func() service.BalanceHoldReview {
		t.Helper()
		p, e := r.BalanceHoldDetails(ctx, 43, 0)
		require.NoError(t, e)
		return p.Items[1]
	}
	row := read()
	requireHoldBlocked(t, row)
	require.Equal(t, "retained_evidence", row.Diagnosis.Reason)
	var veto string
	require.NoError(t, db.QueryRow(`SELECT coalesce(modurelay_hold_objection(43,'unknown','all_rejected',NULL),'clear')`).Scan(&veto))
	require.Equal(t, "incomplete_history", veto)
	cutoff := time.Now().AddDate(0, 0, -91)
	result, err := ArchiveHoldHistory(ctx, db, cutoff, true)
	require.NoError(t, err)
	require.Zero(t, result.ExpiredLookupKeys)
	requireHoldBlocked(t, read())
	// A later independent reservation must not inherit this user's old veto.
	_, err = db.Exec(`UPDATE billing_balance_reservations SET created_at=now()-interval '3 days' WHERE gateway_request_id='unknown'`)
	require.NoError(t, err)
	require.True(t, read().Reviewable)
	for _, apply := range []bool{false, true} {
		result, err = ArchiveHoldHistory(ctx, db, cutoff, apply)
		require.NoError(t, err)
		require.Equal(t, 2, result.ExpiredLookupKeys)
	}
	result, err = ArchiveHoldHistory(ctx, db, cutoff, false)
	require.NoError(t, err)
	require.Zero(t, result.ExpiredLookupKeys)
}

func TestHoldMessagesRouteAndMissingTerminalPostgres(t *testing.T) {
	for _, mode := range []string{"local_404", "attempted_404", "no_observer"} {
		t.Run(mode, func(t *testing.T) {
			r, db := batchFixture(t)
			ctx := t.Context()
			_, err := db.Exec(`UPDATE billing_balance_reservations SET created_at=now()-interval '4 days',hold_origin='{"tracked_http":true,"route":"/v1/messages","client":"message-case","key":778}' WHERE gateway_request_id='unknown'`)
			require.NoError(t, err)
			page, err := r.BalanceHoldDetails(ctx, 43, 0)
			require.NoError(t, err)
			row := page.Items[1]
			require.Equal(t, "handoff_unknown", row.Diagnosis.Reason)
			requireHoldBlocked(t, row)
			if mode == "no_observer" {
				return
			}
			_, err = db.Exec(`INSERT INTO ops_error_logs(user_id,api_key_id,request_id,client_request_id,request_path,status_code,error_phase) VALUES(43,778,'unknown','message-case','/v1/messages',404,'routing')`)
			require.NoError(t, err)
			if mode == "attempted_404" {
				_, err = db.Exec(`UPDATE ops_error_logs SET status_code=502,upstream_status_code=404,upstream_errors='[{"account_id":885,"upstream_status_code":404}]' WHERE request_id='unknown'`)
				require.NoError(t, err)
			}
			// Even a stale non-dispatch proof must not override a known upstream attempt.
			err = r.ReleaseProvenHolds(ctx, 43, []string{row.ReservationID}, "never_sent", service.HoldProofKeys{ClientID: "message-case", APIKeyID: 778})
			if mode == "local_404" {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, errHoldQuarantined)
			}
			summary, err := r.GetBalanceReservationSummary(ctx, 43)
			require.NoError(t, err)
			require.Equal(t, "1.00000000", summary.Balance)
			if mode == "local_404" {
				require.Equal(t, "0.30000000", summary.Reserved)
			} else {
				require.Equal(t, "0.40000000", summary.Reserved)
			}
		})
	}
}

func TestHoldMessagesMissingProviderIDPostgres(t *testing.T) {
	for _, tc := range []struct{ wire, upstream int }{{400, 400}, {502, 404}, {502, 524}} {
		t.Run(fmt.Sprintf("gateway_%d_upstream_%d", tc.wire, tc.upstream), func(t *testing.T) {
			r, db := batchFixture(t)
			ctx := t.Context()
			_, err := db.Exec(`UPDATE billing_balance_reservations SET hold_origin=jsonb_build_object('tracked_http',true,'key',777,'route','/v1/messages','client','c1','terminal',
                jsonb_build_object('at',now()-interval '22 hours','status',$1::int,'attempts',jsonb_build_array(jsonb_build_object('account_id',885,'upstream_status_code',$2::int))))
                WHERE gateway_request_id='first'`, tc.wire, tc.upstream)
			require.NoError(t, err)
			_, err = db.Exec(`UPDATE ops_error_logs SET status_code=$1,upstream_status_code=$2,upstream_errors=jsonb_build_array(jsonb_build_object('account_id',885,'upstream_status_code',$2::int)) WHERE request_id='first'`, tc.wire, tc.upstream)
			require.NoError(t, err)
			p, err := r.BalanceHoldDetails(ctx, 42, 0)
			require.NoError(t, err)
			row := p.Items[0]
			require.Equal(t, "incomplete_history", row.Diagnosis.Reason)
			requireHoldBlocked(t, row)
			require.Equal(t, tc.wire, row.Diagnosis.WireStatus)
			require.Equal(t, tc.upstream, row.Diagnosis.UpstreamStatus)
			assertProtectedBalanceState(t, db, "1", "0.50000001", 2, 0)
		})
	}
}
