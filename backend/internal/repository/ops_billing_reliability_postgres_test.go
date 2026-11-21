package repository

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/billingobserve"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestBillingObserverSuccessUsesDurableSettlementProofPostgres(t *testing.T) {
	db := monitoringFinancialTestDB(t)
	ctx := context.Background()
	billing := NewUsageBillingRepository(nil, db)
	cmd := &service.UsageBillingCommand{RequestID: "durable-success", APIKeyID: 1, UserID: 1, BalanceCost: 2}
	result, err := billing.Apply(ctx, cmd)
	require.NoError(t, err)
	require.True(t, result.Applied)
	var state string
	require.NoError(t, db.QueryRow(`SELECT state FROM ops_billing_intents WHERE request_id=$1`, cmd.RequestID).Scan(&state))
	require.Equal(t, "pending", state, "successful debit needs no second observer transaction; worker confirms durable proof")
	require.NoError(t, (&opsRepository{db: db}).ReconcileBillingUsage(ctx, time.Now().Add(3*time.Minute)))
	require.NoError(t, db.QueryRow(`SELECT state FROM ops_billing_intents WHERE request_id=$1`, cmd.RequestID).Scan(&state))
	require.Equal(t, "committed", state)
	result, err = billing.Apply(ctx, cmd)
	require.NoError(t, err)
	require.False(t, result.Applied)
	var balance string
	require.NoError(t, db.QueryRow(`SELECT balance::text FROM users WHERE id=1`).Scan(&balance))
	require.Equal(t, "8.00000000", balance)
}

func TestBillingBatchPreservesDurableSettlementProofPostgres(t *testing.T) {
	db := monitoringFinancialTestDB(t)
	ctx := context.Background()
	billing := NewUsageBillingRepository(nil, db)
	expected := 2.0
	cmds := []*service.UsageBillingCommand{
		{RequestID: "batch-cost", APIKeyID: 1, UserID: 1, BalanceCost: 2, ExpectedUsageCost: &expected},
		{RequestID: "batch-no-cost-evidence", APIKeyID: 1, UserID: 1, BalanceCost: 1},
	}
	outcomes, err := billing.ApplyBatch(ctx, cmds)
	require.NoError(t, err)
	require.Len(t, outcomes, 2)
	var instance string
	for i, cmd := range cmds {
		require.NoError(t, outcomes[i].Err)
		require.True(t, outcomes[i].Result.Applied)
		var cost sql.NullFloat64
		var instanceID string
		require.NoError(t, db.QueryRow(`
			SELECT expected_usage_cost, observation_instance_id FROM usage_billing_dedup
			WHERE request_id=$1 AND observation_operation='usage' AND observation_user_id=1
		`, cmd.RequestID).Scan(&cost, &instanceID))
		require.NotEmpty(t, instanceID)
		if i == 0 {
			require.Equal(t, sql.NullFloat64{Float64: expected, Valid: true}, cost)
			instance = instanceID
		} else {
			require.False(t, cost.Valid)
			require.Equal(t, instance, instanceID)
		}
	}

	require.NoError(t, (&opsRepository{db: db}).ReconcileBillingUsage(ctx, time.Now().Add(3*time.Minute)))
	var committed int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM ops_billing_intents WHERE state='committed'`).Scan(&committed))
	require.Equal(t, 2, committed)
	replay, err := billing.ApplyBatch(ctx, cmds)
	require.NoError(t, err)
	require.Len(t, replay, 2)
	for _, outcome := range replay {
		require.NoError(t, outcome.Err)
		require.False(t, outcome.Result.Applied)
	}
	var balance float64
	require.NoError(t, db.QueryRow(`SELECT balance FROM users WHERE id=1`).Scan(&balance))
	require.Equal(t, 7.0, balance)
}

func TestBillingCrashCoverageRequiresAuditedReviewPostgres(t *testing.T) {
	db := monitoringFinancialTestDB(t)
	ctx := context.Background()
	repo := &opsRepository{db: db}
	billingobserve.Register("crashed-observer", db)
	repo.FlushBillingRecordingGaps(ctx)
	_, err := db.Exec(`UPDATE ops_billing_recording_gaps SET observer_heartbeat_at=NOW()-INTERVAL '4 minutes' WHERE instance_id='crashed-observer'`)
	require.NoError(t, err)
	page, err := repo.ListBillingCenterRecordingGaps(ctx, 1, 20)
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	require.True(t, page.Items[0].CoverageUnknown, "zero missed events cannot prove coverage after an unclean exit")
	require.Zero(t, page.Items[0].MissedCount)
	health, err := repo.GetBillingCenterHealth(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 1, health.UnacknowledgedGapCount)
	require.Error(t, repo.AcknowledgeBillingRecordingGap(ctx, "crashed-observer", 1, ""))
	require.NoError(t, repo.AcknowledgeBillingRecordingGap(ctx, "crashed-observer", 1, "reviewed durable ledger for uncertain interval"))
	page, err = repo.ListBillingCenterRecordingGaps(ctx, 1, 20)
	require.NoError(t, err)
	require.Len(t, page.Items, 1, "review history remains visible")
	require.False(t, page.Items[0].CoverageUnknown)
	var audits int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM ops_billing_recording_gap_audit WHERE instance_id='crashed-observer'`).Scan(&audits))
	require.Equal(t, 1, audits)
}

func TestBillingObserverGracefulCloseDoesNotInventCrashGapPostgres(t *testing.T) {
	db := monitoringFinancialTestDB(t)
	repo := &opsRepository{db: db}
	billingobserve.Register("graceful-observer", db)
	repo.CloseBillingObservations(context.Background())
	_, err := db.Exec(`UPDATE ops_billing_recording_gaps SET observer_heartbeat_at=NOW()-INTERVAL '4 minutes'`)
	require.NoError(t, err)
	health, err := repo.GetBillingCenterHealth(context.Background())
	require.NoError(t, err)
	require.Zero(t, health.UnacknowledgedGapCount)
	page, err := repo.ListBillingCenterRecordingGaps(context.Background(), 1, 20)
	require.NoError(t, err)
	require.Empty(t, page.Items, "healthy registrations are not gap history")
}

func TestBillingCommittedMetadataRetainsUnregisteredCrashUncertaintyPostgres(t *testing.T) {
	db := monitoringFinancialTestDB(t)
	_, err := db.Exec(`INSERT INTO usage_billing_dedup(request_id,api_key_id,request_fingerprint,created_at,
 observation_instance_id,observation_operation,observation_user_id)
 VALUES('unregistered-crash',1,'durable-fp',NOW()-INTERVAL '10 minutes','crashed-before-observer-registration','usage',1)`)
	require.NoError(t, err)
	repo := &opsRepository{db: db}
	require.NoError(t, repo.ReconcileBillingUsage(context.Background(), time.Now()))
	page, err := repo.ListBillingCenterRecordingGaps(context.Background(), 1, 20)
	require.NoError(t, err)
	require.Len(t, page.Items, 1, "committed metadata must retain the observer identity even if the first independent registration failed")
	require.True(t, page.Items[0].CoverageUnknown)
	require.Zero(t, page.Items[0].MissedCount, "exact crash-loss counts cannot be reconstructed")
}

func TestBillingObservationTimeoutRecoversEvidenceWithoutReplayingDebitPostgres(t *testing.T) {
	t.Setenv("OPS_BILLING_OBSERVATION_TIMEOUT_MS", "20")
	db := monitoringFinancialTestDB(t)
	db.SetMaxOpenConns(4)
	ctx := context.Background()
	locked, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = locked.Rollback() }()
	_, err = locked.Exec(`LOCK TABLE ops_billing_intents IN ACCESS EXCLUSIVE MODE`)
	require.NoError(t, err)
	billing := &usageBillingRepository{db: db, observeBilling: true}
	cmd := &service.UsageBillingCommand{RequestID: "observer-timeout", APIKeyID: 1, UserID: 1, BalanceCost: 2}
	result, err := billing.Apply(ctx, cmd)
	require.NoError(t, err, "observer timeout must not roll back a valid debit")
	require.True(t, result.Applied)
	require.NoError(t, locked.Rollback())
	repo := &opsRepository{db: db}
	require.NoError(t, repo.ReconcileBillingUsage(ctx, time.Now().Add(4*time.Minute)))
	var state, balance string
	require.NoError(t, db.QueryRow(`SELECT state FROM ops_billing_intents WHERE request_id='observer-timeout'`).Scan(&state))
	require.Equal(t, "committed", state)
	require.NoError(t, db.QueryRow(`SELECT balance::text FROM users WHERE id=1`).Scan(&balance))
	require.Equal(t, "8.00000000", balance)
	page, err := repo.ListBillingCenterRecordingGaps(ctx, 1, 20)
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	require.Greater(t, page.Items[0].MissedCount, page.Items[0].AcknowledgedCount, "recovering one proven settlement never auto-confirms aggregate gaps")
	require.NoError(t, repo.ReconcileBillingUsage(ctx, time.Now().Add(5*time.Minute)))
	result, err = billing.Apply(ctx, cmd)
	require.NoError(t, err)
	require.False(t, result.Applied)
	require.NoError(t, db.QueryRow(`SELECT balance::text FROM users WHERE id=1`).Scan(&balance))
	require.Equal(t, "8.00000000", balance)
}

func TestBillingRunnerLockSkipAndCancellationPreserveCheckpointPostgres(t *testing.T) {
	db := monitoringTestDB(t)
	db.SetMaxOpenConns(3)
	ctx := context.Background()
	locked, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = locked.Rollback() }()
	_, err = locked.Exec(`SELECT pg_advisory_xact_lock(273002)`)
	require.NoError(t, err)
	repo := &opsRepository{db: db}
	run, err := repo.RunBillingReconciliation(ctx, time.Now())
	require.NoError(t, err)
	require.True(t, run.Skipped)
	require.Equal(t, "lock_held", run.SkipReason)
	require.NoError(t, locked.Rollback())
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	_, err = repo.RunBillingReconciliation(canceled, time.Now())
	require.Error(t, err)
	var rows int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM ops_billing_reconciliation_snapshot`).Scan(&rows))
	require.Zero(t, rows)
	require.NoError(t, repo.ReconcileBillingUsage(ctx, time.Now()))
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM ops_billing_reconciliation_snapshot`).Scan(&rows))
	require.Equal(t, 1, rows)
}

func TestBillingRunnerFailedCheckpointRollsBackFindingsPostgres(t *testing.T) {
	db := monitoringTestDB(t)
	_, err := db.Exec(`INSERT INTO usage_billing_dedup(request_id,api_key_id,request_fingerprint,expected_usage_cost,created_at)
 VALUES('rollback-checkpoint',1,'fp',1,NOW()-INTERVAL '5 minutes');
 CREATE FUNCTION fail_checkpoint() RETURNS trigger LANGUAGE plpgsql AS $$BEGIN RAISE EXCEPTION 'injected checkpoint outage'; END$$;
 CREATE TRIGGER injected BEFORE INSERT OR UPDATE ON ops_billing_reconciliation_snapshot FOR EACH ROW EXECUTE FUNCTION fail_checkpoint()`)
	require.NoError(t, err)
	repo := &opsRepository{db: db}
	require.Error(t, repo.ReconcileBillingUsage(context.Background(), time.Now()))
	var rows int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM ops_billing_reconciliation_findings`).Scan(&rows))
	require.Zero(t, rows, "checkpoint and recovered monitoring evidence commit atomically")
	_, err = db.Exec(`DROP TRIGGER injected ON ops_billing_reconciliation_snapshot`)
	require.NoError(t, err)
	require.NoError(t, repo.ReconcileBillingUsage(context.Background(), time.Now()))
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM ops_billing_reconciliation_findings`).Scan(&rows))
	require.Equal(t, 1, rows)
}

func TestBillingObserverCommittedLabelIsNotSettlementProofPostgres(t *testing.T) {
	db := monitoringFinancialTestDB(t)
	ctx := context.Background()
	observer := &usageBillingRepository{db: db, observeBilling: true}
	cmd := &service.UsageBillingCommand{RequestID: "label-without-ledger", APIKeyID: 1, UserID: 1, BalanceCost: 2}
	cmd.Normalize()
	id := observer.beginBillingObservation(cmd.RequestID, cmd.APIKeyID, cmd.RequestFingerprint, "usage", cmd.UserID, cmd)
	require.Positive(t, id)
	_, err := db.Exec(`UPDATE ops_billing_intents SET state='committed' WHERE id=$1`, id)
	require.NoError(t, err)
	require.NoError(t, (&opsRepository{db: db}).ReconcileBillingUsage(ctx, time.Now().Add(3*time.Minute)))
	var state, balance string
	require.NoError(t, db.QueryRow(`SELECT state FROM ops_billing_compensation_outbox WHERE intent_id=$1`, id).Scan(&state))
	require.Equal(t, "manual_required", state, "only composite immutable dedup evidence proves commit")
	require.NoError(t, db.QueryRow(`SELECT balance::text FROM users WHERE id=1`).Scan(&balance))
	require.Equal(t, "10.00000000", balance)
}

func TestBillingArchivedFindingCanRecoverWithCompositeEvidencePostgres(t *testing.T) {
	db := monitoringTestDB(t)
	ctx := context.Background()
	now := time.Now().UTC()
	_, err := db.Exec(`INSERT INTO usage_billing_dedup(request_id,api_key_id,request_fingerprint,created_at,expected_usage_cost)
 VALUES('archived-missing',1,'fingerprint-a',$1,2.5),('archived-missing',2,'fingerprint-b',$1,4)`, now.Add(-10*time.Minute))
	require.NoError(t, err)
	repo := &opsRepository{db: db}
	require.NoError(t, repo.ReconcileBillingUsage(ctx, now))
	_, err = db.Exec(`INSERT INTO usage_billing_dedup_archive(request_id,api_key_id,request_fingerprint,created_at,expected_usage_cost)
 SELECT request_id,api_key_id,request_fingerprint,created_at,expected_usage_cost FROM usage_billing_dedup;
 DELETE FROM usage_billing_dedup;
 INSERT INTO usage_logs(request_id,api_key_id,actual_cost) VALUES('archived-missing',1,2.5)`)
	require.NoError(t, err)
	require.NoError(t, repo.ReconcileBillingUsage(ctx, now.Add(time.Minute)))
	result, err := repo.GetBillingReconciliation(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 1, *result.MissingUsageLogs, "matching one key must neither lose nor close another key's finding")
	var resolved int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM ops_billing_reconciliation_findings WHERE resolved_at IS NOT NULL`).Scan(&resolved))
	require.Equal(t, 1, resolved)
}

func TestBillingCursorDoesNotPassUncommittedSettlementPostgres(t *testing.T) {
	db := monitoringTestDB(t)
	db.SetMaxOpenConns(3)
	ctx := context.Background()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.Exec(`INSERT INTO usage_billing_dedup(request_id,api_key_id,request_fingerprint,expected_usage_cost) VALUES('delayed-commit',1,'f',1)`)
	require.NoError(t, err)
	repo := &opsRepository{db: db}
	now := time.Now().Add(10 * time.Minute)
	require.NoError(t, repo.ReconcileBillingUsage(ctx, now))
	require.NoError(t, tx.Commit())
	require.NoError(t, (&opsRepository{db: db}).ReconcileBillingUsage(ctx, now.Add(time.Minute)))
	result, err := repo.GetBillingReconciliation(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 1, *result.MissingUsageLogs, "checkpoint must remain before transactions that can still publish evidence")
}

func TestBillingCursorRewindsForLateCommitFromTransactionBeforeCursorPostgres(t *testing.T) {
	db := monitoringTestDB(t)
	db.SetMaxOpenConns(4)
	ctx := context.Background()
	repo := &opsRepository{db: db}

	// The first run advances the durable cursor into the future relative to the
	// disposable database clock. The long transaction starts before that cursor,
	// but commits its settlement only after the next run has already checkpointed.
	firstNow := time.Now().UTC().Add(5 * time.Minute)
	require.NoError(t, repo.ReconcileBillingUsage(ctx, firstNow))

	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	_, err = tx.Exec(`INSERT INTO usage_billing_dedup(request_id,api_key_id,request_fingerprint,expected_usage_cost)
 VALUES('late-cursor-commit',1,'f',1)`)
	require.NoError(t, err)

	// While the transaction is open, reconciliation must move its cursor back
	// with overlap. Otherwise the settlement's created_at (xact_start) is below
	// the persisted cursor forever.
	require.NoError(t, repo.ReconcileBillingUsage(ctx, firstNow.Add(time.Minute)))
	beforeCommit, err := repo.GetBillingReconciliation(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 0, *beforeCommit.MissingUsageLogs, "uncommitted settlements must not produce findings")
	require.NoError(t, tx.Commit())

	require.NoError(t, repo.ReconcileBillingUsage(ctx, firstNow.Add(2*time.Minute)))
	result, err := repo.GetBillingReconciliation(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 1, *result.MissingUsageLogs, "a settlement committed by a transaction that started before the cursor must be scanned")
}

func TestBillingHeartbeatRetainsHistoryAfterRecoveryPostgres(t *testing.T) {
	db := monitoringTestDB(t)
	_, err := db.Exec(`CREATE TABLE ops_job_heartbeats(job_name TEXT PRIMARY KEY,last_run_at TIMESTAMPTZ,last_success_at TIMESTAMPTZ,last_error_at TIMESTAMPTZ,last_error TEXT,last_duration_ms BIGINT,last_result TEXT,updated_at TIMESTAMPTZ NOT NULL)`)
	require.NoError(t, err)
	repo := &opsRepository{db: db}
	failedAt := time.Now().UTC().Add(-time.Minute)
	message := "Billing reconciliation unavailable: database_timeout"
	require.NoError(t, repo.UpsertJobHeartbeat(context.Background(), &service.OpsUpsertJobHeartbeatInput{JobName: "ops_billing_reconciliation", LastRunAt: &failedAt, LastErrorAt: &failedAt, LastError: &message}))
	succeededAt := time.Now().UTC()
	require.NoError(t, repo.UpsertJobHeartbeat(context.Background(), &service.OpsUpsertJobHeartbeatInput{JobName: "ops_billing_reconciliation", LastRunAt: &succeededAt, LastSuccessAt: &succeededAt}))
	items, err := repo.ListJobHeartbeats(context.Background())
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.NotNil(t, items[0].LastErrorAt)
	require.Equal(t, &message, items[0].LastError)
	require.True(t, items[0].LastSuccessAt.After(*items[0].LastErrorAt))
}
