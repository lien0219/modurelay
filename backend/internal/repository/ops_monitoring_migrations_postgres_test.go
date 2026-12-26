package repository

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/stretchr/testify/require"
)

func newMonitoringMigrationDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("MODURELAY_MONITORING_TEST_DSN")
	if dsn == "" {
		t.Skip("set MODURELAY_MONITORING_TEST_DSN to a disposable PostgreSQL with CREATEDB privilege")
	}
	admin, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = admin.Close() })
	name := fmt.Sprintf("monitoring_migrations_%d", time.Now().UnixNano())
	_, err = admin.Exec("CREATE DATABASE " + name)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, cleanupErr := admin.Exec("DROP DATABASE " + name)
		if cleanupErr != nil {
			t.Errorf("remove disposable migration database: %v", cleanupErr)
		}
	})
	targetDSN := dsn + " dbname=" + name
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		u, parseErr := url.Parse(dsn)
		require.NoError(t, parseErr)
		u.Path = "/" + name
		query := u.Query()
		query.Del("dbname")
		u.RawQuery = query.Encode()
		targetDSN = u.String()
	}
	db, err := sql.Open("postgres", targetDSN)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// Use the production runner, which executes each whole SQL file, rather than
// a test-only Goose Up parser. A fresh database also covers historical schema
// interactions (notably the legacy silence table) before migrations 271–275.
func TestMonitoringProductionMigrationsPostgres(t *testing.T) {
	db := newMonitoringMigrationDB(t)
	var err error
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	require.NoError(t, ApplyMigrations(ctx, db))
	// Restarting an upgraded instance must pass checksum validation as well.
	require.NoError(t, ApplyMigrations(ctx, db))
	for _, table := range []string{
		"ops_alert_rule_states", "ops_alert_resource_states", "ops_alert_silences",
		"ops_alert_deliveries", "ops_alert_incidents", "ops_billing_reconciliation_snapshot", "ops_kubernetes_events",
		"ops_billing_intents", "ops_billing_compensation_outbox", "ops_billing_operation_audit", "ops_billing_operational_snapshot",
		"ops_account_ledger_heads", "ops_account_ledger_entries", "ops_billing_recording_gaps", "ops_billing_recording_gap_audit",
		"billing_balance_reservations", "billing_balance_reservation_totals", "billing_usage_settlement_jobs",
		"gateway_admission_policy", "gateway_admission_grants",
		"billing_balance_release_proofs", "billing_balance_review_audit", "billing_balance_review_batches",
		"billing_hold_provider_evidence", "billing_hold_patrol", "billing_hold_proof_archive", "billing_hold_review_archive",
		"billing_hold_completed_history_idx", "billing_review_history_idx",
		"billing_hold_release_links", "billing_hold_late_charges", "billing_hold_waivers", "billing_hold_exception_reference",
		"billing_hold_intent_reservation_idx", "billing_hold_intent_review_idx", "billing_hold_origin_client_idx", "billing_hold_gateway_idx",
		"billing_hold_retained_evidence", "billing_hold_settlement_fences", "billing_hold_maintenance", "billing_hold_job_request_idx", "billing_hold_proof_client_idx", "billing_hold_recovery_pauses", "billing_hold_retired_usage_keys",
	} {
		var exists bool
		require.NoError(t, db.QueryRowContext(ctx, "SELECT to_regclass($1) IS NOT NULL", table).Scan(&exists))
		require.True(t, exists, table+" must survive the entire migration file")
	}
	for table, column := range map[string]string{"ops_alert_rules": "min_requests", "ops_system_metrics": "capacity"} {
		var exists bool
		require.NoError(t, db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.columns
			WHERE table_schema='public' AND table_name=$1 AND column_name=$2)`, table, column).Scan(&exists))
		require.True(t, exists, table+"."+column)
	}
	// Exercise the queue against production columns, constraints and account
	// projections, not just the minimal fixtures in the focused failure tests.
	_, err = db.ExecContext(ctx, `INSERT INTO users (id,email,password_hash,balance) VALUES (42,'fixture@example.test','fixture',1);
		INSERT INTO accounts (id,name,platform,type) VALUES (60,'fixture','openai','apikey');
		INSERT INTO api_keys (id,user_id,key,name) VALUES (15,42,'fixture-only','fixture');`)
	require.NoError(t, err)
	event := makeDurableUsageEvent(t, db, "full-schema-settlement", 42, .2)
	writer, ok := NewUsageBillingRepository(nil, db).(*usageBillingRepository)
	require.True(t, ok, "expected the PostgreSQL usage repository")
	require.NoError(t, writer.EnqueueDurableUsage(ctx, event))
	batch, err := writer.SettleDurableUsageBatch(ctx, 16)
	require.NoError(t, err)
	require.Equal(t, 1, batch.Processed)
	require.Zero(t, batch.Quarantined)
	assertProtectedBalanceState(t, db, "0.8", "0", 0, 1)
	var observationCost float64
	require.NoError(t, db.QueryRowContext(ctx, `SELECT actual_cost FROM usage_logs WHERE request_id=$1`, event.Command.RequestID).Scan(&observationCost))
	require.InDelta(t, .2, observationCost, 1e-9)
	var expected float64
	require.NoError(t, db.QueryRowContext(ctx, `SELECT expected_usage_cost FROM usage_billing_dedup WHERE request_id=$1 AND observation_instance_id IS NOT NULL`, event.Command.RequestID).Scan(&expected))
	require.InDelta(t, .2, expected, 1e-9)
	var jobs, revision int
	var projectedBalance float64
	var gap bool
	require.NoError(t, db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM billing_usage_settlement_jobs), ops_ledger_revision, ops_balance_expected, ops_ledger_coverage_gap FROM users WHERE id=$1`, event.Command.UserID).Scan(&jobs, &revision, &projectedBalance, &gap))
	require.Zero(t, jobs)
	require.Equal(t, 2, revision, "the production account projection advances on debit")
	require.InDelta(t, .8, projectedBalance, 1e-9)
	require.False(t, gap)
	// Verify recovery functions and both read projections against the actual
	// migrated schema (including legacy usage_log and ops_error_log types).
	r := &userRepository{sql: db}
	const hold = "90000000-0000-4000-8000-000000000001"
	_, err = db.ExecContext(ctx, `UPDATE billing_balance_reservation_totals SET reserved_usd=0.1 WHERE user_id=42;
        INSERT INTO billing_balance_reservations(user_id,reservation_id,amount_usd,gateway_request_id,created_at)
        VALUES(42,'90000000-0000-4000-8000-000000000001',0.1,'full-schema-proof',now()-interval '3 hours')`)
	require.NoError(t, err)
	page, err := r.BalanceHoldDetails(ctx, 42, 0)
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	require.False(t, page.Items[0].Reviewable)
	require.Equal(t, "missing_ops", page.Items[0].Diagnosis.Reason)
	require.Equal(t, "exception_young", page.Items[0].Diagnosis.Barrier)
	health, _, err := r.SampleHoldPatrol(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 1, health.MissingProof)
	require.NoError(t, r.ReleaseProvenHolds(ctx, 42, []string{hold}, "never_sent"))
	assertProtectedBalanceState(t, db, "0.8", "0", 0, 1)
	// No invented log or API key for the pre-upgrade exception, including
	// when all production ledger/audit triggers are installed.
	_, err = db.ExecContext(ctx, `UPDATE billing_balance_reservation_totals SET reserved_usd=0.1 WHERE user_id=42;
        INSERT INTO billing_balance_reservations(user_id,reservation_id,amount_usd,gateway_request_id,created_at)
        VALUES(42,'90000000-0000-4000-8000-000000000002',0.1,'full-schema-orphan',now()-interval '2 days')`)
	require.NoError(t, err)
	page, err = r.BalanceHoldDetails(ctx, 42, 0)
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	require.Equal(t, "orphan", page.Items[0].ExceptionKind)
	receipt, err := r.WaiveBalanceHolds(ctx, 7, 42, exceptionRequest(page.Items[0]))
	require.NoError(t, err)
	var audited bool
	require.NoError(t, db.QueryRowContext(ctx, `SELECT error_id IS NULL AND api_key_id IS NULL AND exception_detail->'diagnosis'->>'reason'='missing_ops' FROM billing_balance_review_audit WHERE waiver_id=$1`, receipt.ID).Scan(&audited))
	require.True(t, audited)
	assertProtectedBalanceState(t, db, "0.8", "0", 0, 1)
}

// Exercise upgrades with legacy rows, not just a clean install. Neither the
// migration nor a restart is allowed to turn a historical gap into a release.
func TestHoldEvidenceUpgradePostgres(t *testing.T) {
	db := newMonitoringMigrationDB(t)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	prior := fstest.MapFS{}
	files, err := fs.Glob(migrations.FS, "*.sql")
	require.NoError(t, err)
	for _, file := range files {
		if file >= "326_" {
			continue
		}
		raw, err := migrations.FS.ReadFile(file)
		require.NoError(t, err)
		prior[file] = &fstest.MapFile{Data: raw}
	}
	require.NoError(t, applyMigrationsFS(ctx, db, prior))
	_, err = db.ExecContext(ctx, `INSERT INTO users(id,email,password_hash,balance) VALUES(42,'upgrade@example.test','fixture',1);
        INSERT INTO billing_balance_reservation_totals(user_id,reserved_usd) VALUES(42,0.3);
        INSERT INTO billing_balance_reservations(user_id,reservation_id,amount_usd,gateway_request_id,created_at) VALUES
          (42,'90000000-0000-4000-8000-000000000001',0.1,'old-proof',now()-interval '3 days'),
          (42,'90000000-0000-4000-8000-000000000002',0.2,'old-hold',now()-interval '3 days');
        INSERT INTO ops_system_logs(level,message,user_id,api_key_id,request_id,client_request_id) VALUES
          ('info','fixture',42,15,'old-proof','billed'),('info','fixture',42,15,'old-hold','shared'),('info','fixture',42,15,'closed','shared');
        INSERT INTO usage_billing_dedup_archive(request_id,api_key_id,request_fingerprint,created_at,observation_user_id,balance_cost)
          VALUES('client:billed',15,'fp',now(),42,0.08);
        SELECT modurelay_record_hold_proofs(42,ARRAY['90000000-0000-4000-8000-000000000001'::uuid],'never_sent')`)
	require.NoError(t, err)
	require.NoError(t, ApplyMigrations(ctx, db))
	require.NoError(t, ApplyMigrations(ctx, db))
	assertProtectedBalanceState(t, db, "1", "0.3", 2, 0)
	var untouched int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT count(*) FROM billing_balance_reservations WHERE hold_origin IS NULL AND review_event IS NULL`).Scan(&untouched))
	require.Equal(t, 2, untouched)
	r := &userRepository{sql: db}
	page, err := r.BalanceHoldDetails(ctx, 42, 0)
	require.NoError(t, err)
	require.Equal(t, "correlation_conflict", page.Items[0].Diagnosis.Reason)
	_, err = db.ExecContext(ctx, `DELETE FROM ops_system_logs WHERE request_id='closed'`)
	require.NoError(t, err)
	require.NoError(t, r.RecoverBalanceHolds(ctx))
	page, err = r.BalanceHoldDetails(ctx, 42, 0)
	require.NoError(t, err)
	require.Len(t, page.Items, 2)
	require.Equal(t, "retained_evidence", page.Items[0].Diagnosis.Reason)
	require.Equal(t, "billing_evidence", page.Items[1].ConflictReason)
	for _, row := range page.Items {
		requireHoldBlocked(t, row)
	}
	assertProtectedBalanceState(t, db, "1", "0.3", 2, 0)
}
