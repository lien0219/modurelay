package repository

import (
	"context"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

const conflictHoldID = "10000000-0000-4000-8000-000000000001"
const peerHoldID = "10000000-0000-4000-8000-000000000002"

// An originally verified rejection is not sufficient authority to release
// if a provider statement or a local posting arrives before the second commit.
func TestHoldConflictEvidencePostgres(t *testing.T) {
	for _, tc := range []struct{ name, change string }{
		{"billed", ``},
		{"usage", `INSERT INTO usage_logs(api_key_id,request_id,upstream_request_id,actual_cost) VALUES(777,'client:c1','try-1',0.05)`},
		{"zero_usage", `INSERT INTO usage_logs(api_key_id,request_id,actual_cost) VALUES(777,'client:c1',0)`},
		{"upstream_usage", `INSERT INTO usage_logs(api_key_id,request_id,upstream_request_id,actual_cost) VALUES(777,'separate','try-2',0.05)`},
		{"dedup", `INSERT INTO usage_billing_dedup(request_id,api_key_id,request_fingerprint) VALUES('local:first',777,'abc')`},
		{"archive", `INSERT INTO usage_billing_dedup_archive(request_id,api_key_id,request_fingerprint) VALUES('try-1',777,'abc')`},
		{"intent", `INSERT INTO ops_billing_intents(user_id,api_key_id,request_id,request_fingerprint,operation,payload) VALUES(42,777,'first','abc','usage','{}')`},
		{"partial", `INSERT INTO billing_hold_provider_evidence(account_id,upstream_request_id,verdict,evidence_ref) VALUES('56','try-2','unbilled','partial')`},
		{"conflict", `INSERT INTO billing_hold_provider_evidence(account_id,upstream_request_id,verdict,evidence_ref) VALUES('55','try-1','unbilled','first-1'),('55','try-1','billed','first-2')`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, db := batchFixture(t)
			ctx := t.Context()
			ids := []string{conflictHoldID}
			require.NoError(t, r.saveReleaseProof(ctx, 42, ids, "all_rejected"))
			require.NoError(t, r.saveReleaseProof(ctx, 42, []string{peerHoldID}, "never_sent"))
			if tc.name == "billed" {
				_, err := ImportHoldStatement(ctx, db, 55, strings.NewReader("upstream_request_id,verdict,evidence_ref\ntry-1,billed,receipt-001\n"), true)
				require.NoError(t, err)
			} else {
				_, err := db.Exec(tc.change)
				require.NoError(t, err)
			}
			require.NoError(t, r.RecoverBalanceHolds(ctx))
			var n int
			var balance, reserved string
			require.NoError(t, db.QueryRow(`SELECT (SELECT count(*) FROM billing_balance_reservations WHERE user_id=42 AND reservation_id=$1),u.balance,t.reserved_usd FROM users u JOIN billing_balance_reservation_totals t ON t.user_id=u.id WHERE u.id=42`, conflictHoldID).Scan(&n, &balance, &reserved))
			require.Equal(t, 1, n)
			require.Equal(t, "1.00000000", balance)
			require.Equal(t, "0.30000001", reserved, "a safe sibling must drain")
			var reason string
			var claims int
			require.NoError(t, db.QueryRow(`SELECT conflict_reason,claims FROM billing_balance_release_proofs WHERE reservation_id=$1 AND conflict_at IS NOT NULL AND completed_at IS NULL`, conflictHoldID).Scan(&reason, &claims))
			require.NotEmpty(t, reason)
			sample, _, err := r.SampleHoldPatrol(ctx)
			require.NoError(t, err)
			require.Equal(t, []int64{42}, sample.AttentionUsers)
			require.EqualValues(t, 1, sample.Conflicts)
			require.Equal(t, "0.30000001", sample.ConflictUSD)
			require.Zero(t, sample.Pending)
			require.Zero(t, sample.Repeated)
			// Even if transient evidence ages out and another replica wakes up, a
			// quarantined proof cannot return to the ordinary retry path.
			_, err = db.Exec(`DELETE FROM ops_error_logs;DELETE FROM usage_logs;DELETE FROM billing_hold_provider_evidence;UPDATE billing_balance_release_proofs SET next_check_at=now()`)
			require.NoError(t, err)
			peer := &userRepository{sql: db}
			require.NoError(t, peer.RecoverBalanceHolds(ctx))
			require.Error(t, peer.ReleaseProvenHolds(ctx, 42, ids, "all_rejected"))
			var after int
			require.NoError(t, db.QueryRow(`SELECT p.claims FROM billing_balance_release_proofs p JOIN billing_balance_reservations h USING(user_id,reservation_id) WHERE p.reservation_id=$1 AND p.conflict_at IS NOT NULL AND p.completed_at IS NULL`, conflictHoldID).Scan(&after))
			require.Equal(t, claims, after)
			page, err := peer.BalanceHoldDetails(ctx, 42, 0)
			require.NoError(t, err)
			require.Len(t, page.Items, 1)
			require.False(t, page.Items[0].Reviewable)
			require.Equal(t, "recovery_conflict", page.Items[0].Disposition)
			require.Equal(t, reason, page.Items[0].ConflictReason)
			require.Empty(t, page.Items[0].ReviewSnapshot)
			scan, err := peer.ScanHoldBatch(ctx, 7, service.HoldCursor{})
			require.NoError(t, err)
			require.Equal(t, "recovery_conflict", scan.Items[0].Disposition)
			require.False(t, scan.Items[0].Reviewable)
		})
	}
}

func TestHoldConflictImmediateWithoutOpsPostgres(t *testing.T) {
	for _, tc := range []struct {
		name, setup string
		conflict    bool
	}{
		{"first_of_two", `INSERT INTO billing_hold_provider_evidence(account_id,upstream_request_id,verdict,evidence_ref) VALUES('55','try-1','billed','line-1')`, true},
		{"client_id", `INSERT INTO usage_billing_dedup_archive(request_id,api_key_id,request_fingerprint) VALUES('client:c1',777,'fee')`, true},
		{"other_account_and_key", `INSERT INTO billing_hold_provider_evidence(account_id,upstream_request_id,verdict,evidence_ref) VALUES('56','try-1','billed','line-1');INSERT INTO usage_logs(api_key_id,request_id,actual_cost) VALUES(778,'client:c1',0.05)`, false},
		{"all_unbilled", `INSERT INTO billing_hold_provider_evidence(account_id,upstream_request_id,verdict,evidence_ref) VALUES('55','try-1','unbilled','line-1'),('56','try-2','unbilled','line-2')`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, db := batchFixture(t)
			ctx := t.Context()
			// No log was ever persisted for this request. Deleting a real log
			// would leave a durable retention veto (tested separately).
			_, err := db.Exec(`UPDATE ops_error_logs SET client_request_id='unrelated' WHERE request_id='first'; UPDATE billing_balance_reservations SET gateway_request_id='without-ops' WHERE gateway_request_id='first';` + tc.setup)
			require.NoError(t, err)
			keys := service.HoldProofKeys{APIKeyID: 777, ClientID: "c1", Attempts: []service.HoldProofAttempt{{AccountID: 55, RequestID: "try-1"}, {AccountID: 56, RequestID: "try-2"}}}
			ids := []string{conflictHoldID}
			err = r.ReleaseProvenHolds(ctx, 42, ids, "all_rejected", keys)
			if tc.conflict {
				require.ErrorContains(t, err, "quarantined")
			} else {
				require.NoError(t, err)
			}
			keys.ClientID = "other"
			require.Error(t, r.saveReleaseProof(ctx, 42, ids, "all_rejected", keys), "cannot rebind a proof during replay")
			var held, isolated bool
			require.NoError(t, db.QueryRow(`SELECT EXISTS(SELECT 1 FROM billing_balance_reservations WHERE reservation_id=$1),conflict_at IS NOT NULL FROM billing_balance_release_proofs WHERE reservation_id=$1`, conflictHoldID).Scan(&held, &isolated))
			require.Equal(t, tc.conflict, held)
			require.Equal(t, held, isolated)
		})
	}
}

func TestHoldConflictConcurrentProviderImportPostgres(t *testing.T) {
	r, db := batchFixture(t)
	ctx := t.Context()
	ids := []string{conflictHoldID}
	require.NoError(t, r.saveReleaseProof(ctx, 42, ids, "all_rejected"))
	tx, err := db.Begin()
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.Exec(`INSERT INTO billing_hold_provider_evidence(account_id,upstream_request_id,verdict,evidence_ref) VALUES('55','try-1','billed','line-1')`)
	require.NoError(t, err)
	require.Error(t, r.RecoverBalanceHolds(ctx), "must not release during uncommitted import")
	require.NoError(t, tx.Commit())
	_, err = db.Exec(`UPDATE billing_balance_release_proofs SET next_check_at=now()`)
	require.NoError(t, err)
	require.NoError(t, r.RecoverBalanceHolds(ctx))
	var reason string
	require.NoError(t, db.QueryRow(`SELECT conflict_reason FROM billing_balance_release_proofs WHERE reservation_id=$1`, conflictHoldID).Scan(&reason))
	require.Equal(t, "provider_billed", reason)
	checkBatchState(t, db, false)
}

func TestHoldPressureThresholdsPostgres(t *testing.T) {
	r, db := batchFixture(t)
	ctx := t.Context()
	_, err := db.Exec(`UPDATE billing_balance_reservations SET created_at=now()-interval '3 minutes';
        UPDATE billing_balance_reservations SET amount_usd=0.3 WHERE gateway_request_id='first';
        UPDATE billing_balance_reservations SET amount_usd=0.7 WHERE gateway_request_id='third';
        UPDATE billing_balance_reservation_totals SET reserved_usd=CASE WHEN user_id=42 THEN 0.5 ELSE 0.8 END`)
	require.NoError(t, err)
	read := func() service.HoldPatrol {
		_, err := db.Exec(`UPDATE billing_hold_patrol SET sampled_at=NULL`)
		require.NoError(t, err)
		sample, fresh, err := r.SampleHoldPatrol(ctx)
		require.NoError(t, err)
		require.True(t, fresh)
		return sample
	}
	sample := read()
	require.Equal(t, []int64{43, 42}, sample.AttentionUsers)
	require.EqualValues(t, 1, sample.ElevatedUsers)
	require.EqualValues(t, 1, sample.CriticalUsers)
	require.Zero(t, sample.Aged)
	require.Zero(t, sample.BlockedUsers)
	_, err = db.Exec(`UPDATE billing_balance_reservations SET created_at=now() WHERE gateway_request_id='first';
       UPDATE billing_balance_reservations SET deferred_api_key_id=778,deferred_request_id='video' WHERE gateway_request_id='third';
       INSERT INTO billing_usage_settlement_jobs(user_id,reservation_id,request_id,api_key_id,fingerprint,payload)
       SELECT user_id,reservation_id,'task',777,'abc','{}' FROM billing_balance_reservations WHERE gateway_request_id='second'`)
	require.NoError(t, err)
	sample = read()
	require.Zero(t, sample.ElevatedUsers)
	require.Zero(t, sample.CriticalUsers)
	_, err = db.Exec(`UPDATE users SET balance=0.5 WHERE id=42`)
	require.NoError(t, err)
	depleted, err := r.DepletedHoldWallets(ctx, []int64{42, 43, 100})
	require.NoError(t, err)
	require.Equal(t, []int64{42}, depleted)
	_, err = r.DepletedHoldWallets(ctx, make([]int64, 129))
	require.Error(t, err)
}

func TestHoldConflictLegacyAndScopesPostgres(t *testing.T) {
	r, db := batchFixture(t)
	ctx := t.Context()
	ids := []string{conflictHoldID}
	// Simulate a proof from an old instance during a rolling upgrade.
	_, err := db.Exec(`SELECT modurelay_record_hold_proofs(42,ARRAY[$1::uuid],'all_rejected')`, conflictHoldID)
	require.NoError(t, err)
	_, err = db.Exec(`DELETE FROM ops_error_logs`)
	require.NoError(t, err)
	require.NoError(t, r.RecoverBalanceHolds(ctx))
	var reason string
	require.NoError(t, db.QueryRow(`SELECT conflict_reason FROM billing_balance_release_proofs WHERE reservation_id=$1`, conflictHoldID).Scan(&reason))
	require.Equal(t, "incomplete_history", reason)
	require.Error(t, r.ReleaseProvenHolds(ctx, 42, ids, "all_rejected"))
	checkBatchState(t, db, false)
}

func TestHoldConflictRuntimeIdentityPostgres(t *testing.T) {
	db := recoveryFixture(t)
	ctx := t.Context()
	cfg := &config.Config{}
	cfg.Database.MaxOpenConns = 16
	cfg.Billing.InflightReservation = config.InflightReservationConfig{Enabled: true, EnforceBalanceLimitOnFirstReservation: true}
	svc := service.ProvideBillingCacheService(nil, &userRepository{sql: db}, nil, nil, nil, nil, cfg, nil, nil)
	t.Cleanup(svc.Stop)
	ctx = service.WithHoldAPIKey(ctx, 1234)
	ctx = context.WithValue(ctx, ctxkey.RequestID, "gateway-correlation")
	ctx = context.WithValue(ctx, ctxkey.ClientRequestID, "direct-no-ops")
	h, err := svc.ReserveInflight(ctx, &service.User{ID: 42}, nil, nil, 0.32)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO usage_billing_dedup(request_id,api_key_id,request_fingerprint) VALUES('client:direct-no-ops',1234,'charged')`)
	require.NoError(t, err)
	h.HandlerDone()
	var reason string
	require.NoError(t, db.QueryRow(`SELECT conflict_reason FROM billing_balance_release_proofs WHERE user_id=42 AND correlation->>'api_key_id'='1234' AND correlation->>'client_request_id'='direct-no-ops'`).Scan(&reason))
	require.Equal(t, "billing_evidence", reason)
	var balance, reserved string
	require.NoError(t, db.QueryRow(`SELECT balance,reserved_usd FROM users u JOIN billing_balance_reservation_totals t ON u.id=t.user_id WHERE u.id=42`).Scan(&balance, &reserved))
	require.Equal(t, "1.00000000", balance)
	require.Equal(t, "0.32000000", reserved)
}
