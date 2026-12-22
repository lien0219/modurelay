package repository

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func durableUsageTestDB(t testing.TB) *sql.DB {
	t.Helper()
	db := durableReservationTestDB(t)
	// The production column list defines the shape for this isolated fixture.
	// Existing migration-runner tests separately exercise the full schema.
	cols := strings.Split(usageLogBestEffortColumns, ",")
	require.Len(t, cols, len(usageLogInsertArgTypes))
	var fields []string
	for i, col := range cols {
		typ := usageLogInsertArgTypes[i]
		fields = append(fields, strings.TrimSpace(col)+" "+typ)
	}
	_, err := db.Exec(`DROP TABLE usage_logs; CREATE TABLE usage_logs (` + strings.Join(fields, ",") + `, UNIQUE (request_id,api_key_id));`)
	require.NoError(t, err)
	raw, err := migrations.FS.ReadFile("311_billing_usage_settlement.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(raw))
	require.NoError(t, err)
	return db
}

func makeDurableUsageEvent(t *testing.T, db *sql.DB, request string, userID int64, cost float64) service.DurableUsageEvent {
	t.Helper()
	s := newProtectedBalanceService(t, db, nil)
	// Duplicate provider requests still have independent gateway attempts.
	attempt := uuid.NewString()
	ctx := context.WithValue(t.Context(), ctxkey.RequestID, attempt)
	h, err := s.ReserveInflight(ctx, &service.User{ID: userID}, nil, nil, cost+.025)
	require.NoError(t, err)
	service.MarkInflightBalanceDispatched(service.WithInflightReservation(ctx, h))
	h.HandlerDone()
	var id string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT reservation_id FROM billing_balance_reservations
		WHERE user_id=$1 AND gateway_request_id=$2`, userID, attempt).Scan(&id))
	cmd := service.UsageBillingCommand{RequestID: request, UserID: userID, APIKeyID: 15, AccountID: 60,
		Model: "fixture-model", InputTokens: 10, OutputTokens: 4, BalanceCost: cost, BalanceReservationID: id, ExpectedUsageCost: &cost}
	cmd.Normalize()
	return service.DurableUsageEvent{Version: service.DurableUsageEventVersion, Command: cmd,
		Usage: service.UsageLog{UserID: userID, APIKeyID: 15, AccountID: 60, Model: cmd.Model,
			InputTokens: 10, OutputTokens: 4, RequestID: request, ActualCost: cost, TotalCost: cost, CreatedAt: time.Now()}}
}

func TestDurableUsageSettlementFixtureBindsEachAttemptToItsOwnHold(t *testing.T) {
	db := durableUsageTestDB(t)
	first := makeDurableUsageEvent(t, db, "same-request", 42, .1)
	// The provider request ID may repeat, and wall time is not a hold identity.
	_, err := db.Exec(`UPDATE billing_balance_reservations SET created_at=now()+interval '1 hour' WHERE reservation_id=$1`, first.Command.BalanceReservationID)
	require.NoError(t, err)
	second := makeDurableUsageEvent(t, db, "same-request", 42, .2)
	require.NotEqual(t, first.Command.BalanceReservationID, second.Command.BalanceReservationID)
	var amount float64
	require.NoError(t, db.QueryRow(`SELECT amount_usd FROM billing_balance_reservations WHERE user_id=42 AND reservation_id=$1`, second.Command.BalanceReservationID).Scan(&amount))
	require.InDelta(t, .225, amount, 1e-9)
}

func TestDurableUsageSettlementRecoversAfterProducerExit(t *testing.T) {
	ctx := context.Background()
	db := durableUsageTestDB(t)
	firstPod := &usageBillingRepository{db: db}
	e := makeDurableUsageEvent(t, db, "original", 42, .2)
	require.NoError(t, firstPod.EnqueueDurableUsage(ctx, e))
	require.NoError(t, firstPod.EnqueueDurableUsage(ctx, e), "ambiguous producer ACK can be retried unchanged")
	assertProtectedBalanceState(t, db, "1", "0.225", 1, 0)

	// No request context, credentials or original producer are needed.
	secondPod := &usageBillingRepository{db: db}
	result, err := secondPod.SettleDurableUsageBatch(ctx, 32)
	require.NoError(t, err)
	require.Equal(t, 1, result.Processed)
	require.Len(t, result.Applied, 1)
	assertProtectedBalanceState(t, db, "0.8", "0", 0, 1)
	var cost float64
	require.NoError(t, db.QueryRow(`SELECT actual_cost FROM usage_logs WHERE request_id='original'`).Scan(&cost))
	require.InDelta(t, .2, cost, 1e-9)
	// A separate worker sees no queued command after the successful commit.
	result, err = firstPod.SettleDurableUsageBatch(ctx, 32)
	require.NoError(t, err)
	require.Zero(t, result.Processed)
	assertProtectedBalanceState(t, db, "0.8", "0", 0, 1)
}

func TestDurableUsageSettlementRollsBackLogDebitAndReleaseTogether(t *testing.T) {
	ctx := context.Background()
	db := durableUsageTestDB(t)
	repo := &usageBillingRepository{db: db}
	e := makeDurableUsageEvent(t, db, "retry", 42, .2)
	require.NoError(t, repo.EnqueueDurableUsage(ctx, e))
	_, err := db.Exec(`ALTER TABLE usage_logs RENAME TO usage_logs_test_unavailable`)
	require.NoError(t, err)
	_, err = repo.SettleDurableUsageBatch(ctx, 32)
	require.Error(t, err)
	assertProtectedBalanceState(t, db, "1", "0.225", 1, 0)
	_, err = db.Exec(`ALTER TABLE usage_logs_test_unavailable RENAME TO usage_logs; UPDATE billing_usage_settlement_jobs SET available_at=now()`)
	require.NoError(t, err)
	r, err := (&usageBillingRepository{db: db}).SettleDurableUsageBatch(ctx, 32)
	require.NoError(t, err)
	require.Equal(t, 1, r.Processed)
	assertProtectedBalanceState(t, db, "0.8", "0", 0, 1)
}

func TestDurableUsageSettlementBatchAppendIsolatesConflictingEvents(t *testing.T) {
	ctx := context.Background()
	db := durableUsageTestDB(t)
	repo := &usageBillingRepository{db: db}
	a := makeDurableUsageEvent(t, db, "event-a", 42, .1)
	b := makeDurableUsageEvent(t, db, "event-b", 43, .2)
	conflict := a
	conflict.Command.RequestID = "conflicting-binding"
	conflict.Usage.RequestID = conflict.Command.RequestID
	conflict.Command.BalanceCost = .15
	conflict.Command.ExpectedUsageCost = &conflict.Command.BalanceCost
	conflict.Usage.ActualCost = .15
	conflict.Command.RequestFingerprint = ""
	conflict.Command.Normalize()
	results, err := repo.EnqueueDurableUsageBatch(ctx, []service.DurableUsageEvent{a, b, a, conflict})
	require.NoError(t, err)
	require.Len(t, results, 4)
	require.NoError(t, results[0])
	require.NoError(t, results[1])
	require.NoError(t, results[2])
	require.ErrorIs(t, results[3], service.ErrUsageBillingRequestConflict)
	var count int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM billing_usage_settlement_jobs`).Scan(&count))
	require.Equal(t, 2, count)
}

func TestDurableUsageSettlementAppendMixedReturnedAndExistingBindings(t *testing.T) {
	ctx := context.Background()
	db := durableUsageTestDB(t)
	r := &usageBillingRepository{db: db}
	retry := makeDurableUsageEvent(t, db, "retry-existing", 42, .1)
	stored := makeDurableUsageEvent(t, db, "original-binding", 42, .1)
	require.NoError(t, r.EnqueueDurableUsage(ctx, retry))
	require.NoError(t, r.EnqueueDurableUsage(ctx, stored))
	mismatch := stored
	mismatch.Command.RequestID = "wrong-binding"
	mismatch.Usage.RequestID = mismatch.Command.RequestID
	mismatch.Command.RequestFingerprint = ""
	mismatch.Command.Normalize()
	added := makeDurableUsageEvent(t, db, "new-ordinary", 43, .2)
	missing := makeDurableUsageEvent(t, db, "no-hold", 43, .3)
	require.NoError(t, (&userRepository{sql: db}).ReleaseDurableBalance(ctx, 43, missing.Command.BalanceReservationID))

	outcomes, err := r.EnqueueDurableUsageBatch(ctx, []service.DurableUsageEvent{mismatch, added, missing, retry})
	require.NoError(t, err)
	require.Len(t, outcomes, 4)
	require.ErrorIs(t, outcomes[0], service.ErrUsageBillingRequestConflict)
	require.NoError(t, outcomes[1])
	require.ErrorIs(t, outcomes[2], errDurableUsageHoldMissing)
	require.NoError(t, outcomes[3])
	var names string
	require.NoError(t, db.QueryRow(`SELECT string_agg(request_id, ',' ORDER BY request_id) FROM billing_usage_settlement_jobs`).Scan(&names))
	require.Equal(t, "new-ordinary,original-binding,retry-existing", names, "unresolved bindings must not be replaced or invented")
	assertProtectedBalanceState(t, db, "1", "0.25", 2, 0)
}

func TestDurableUsageSettlementConcurrentConsumersDeduplicateAndQuarantine(t *testing.T) {
	ctx := context.Background()
	db := durableUsageTestDB(t)
	a, b := &usageBillingRepository{db: db}, &usageBillingRepository{db: db}
	one := makeDurableUsageEvent(t, db, "same-request", 42, .2)
	dup := makeDurableUsageEvent(t, db, "same-request", 42, .2)
	conflict := makeDurableUsageEvent(t, db, "same-request", 42, .3)
	other := makeDurableUsageEvent(t, db, "ordinary-user", 43, .1)
	for _, e := range []service.DurableUsageEvent{one, dup, conflict, other} {
		require.NoError(t, a.EnqueueDurableUsage(ctx, e))
	}
	finished := make(chan error, 2)
	for _, repo := range []*usageBillingRepository{a, b} {
		go func(r *usageBillingRepository) {
			for range 12 {
				if _, err := r.SettleDurableUsageBatch(ctx, 8); err != nil {
					finished <- err
					return
				}
			}
			finished <- nil
		}(repo)
	}
	for range 2 {
		require.NoError(t, <-finished)
	}
	assertProtectedBalanceState(t, db, "0.8", "0.325", 1, 2)
	var reason string
	require.NoError(t, db.QueryRow(`SELECT review_reason FROM billing_usage_settlement_jobs`).Scan(&reason))
	require.Equal(t, "dedup_conflict", reason)
	var count int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM usage_logs`).Scan(&count))
	require.Equal(t, 2, count)
}

func TestDurableUsageSettlementDoesNotRewriteHistoricalZeroCost(t *testing.T) {
	ctx := context.Background()
	db := durableUsageTestDB(t)
	r := &usageBillingRepository{db: db}
	e := makeDurableUsageEvent(t, db, "old-gap", 42, .2)
	require.NoError(t, r.EnqueueDurableUsage(ctx, e))
	_, err := db.Exec(`INSERT INTO usage_logs(user_id,api_key_id,account_id,request_id,actual_cost) VALUES (42,15,60,'old-gap',0)`)
	require.NoError(t, err)
	batch, err := r.SettleDurableUsageBatch(ctx, 8)
	require.NoError(t, err)
	require.Equal(t, 1, batch.Quarantined)
	assertProtectedBalanceState(t, db, "1", "0.225", 1, 0)
	var cost float64
	require.NoError(t, db.QueryRow(`SELECT actual_cost FROM usage_logs WHERE request_id='old-gap'`).Scan(&cost))
	require.Zero(t, cost)
}

func TestDurableUsageSettlementBacklogRejectsOnlyAffectedUser(t *testing.T) {
	ctx := context.Background()
	db := durableUsageTestDB(t)
	repo := &usageBillingRepository{db: db}
	e := makeDurableUsageEvent(t, db, "aged-request", 42, .2)
	require.NoError(t, repo.EnqueueDurableUsage(ctx, e))
	_, err := db.Exec(`UPDATE billing_usage_settlement_jobs SET created_at=now()-interval '2 minutes', available_at=now()+interval '3 minutes'`)
	require.NoError(t, err)
	cfg := &config.Config{}
	cfg.Database.MaxOpenConns = 8
	cfg.Billing.InflightReservation = config.InflightReservationConfig{Enabled: true, EnforceBalanceLimitOnFirstReservation: true}
	cfg.Billing.DurableUsageSettlement = config.DurableUsageSettlementConfig{Enabled: true, Workers: 1, BatchSize: 16, MaxInFlight: 8, MaxInFlightPerUser: 2, MaxPendingAgeSeconds: 5}
	userRepo := NewUserRepository(nil, db)
	svc := service.NewBillingCacheService(nil, userRepo, nil, nil, nil, nil, cfg, nil)
	t.Cleanup(svc.Stop)
	lane, err := service.ProvideUsageBillingLaneCombiner(repo, cfg, svc, userRepo, nil, nil)
	require.NoError(t, err)
	t.Cleanup(lane.Stop)
	user := &service.User{ID: 42}
	require.Eventually(t, func() bool {
		_, release, err := svc.AdmitDurableUsage(ctx, &service.APIKey{User: user})
		if err == nil {
			release()
			return true
		}
		return false
	}, 3*time.Second, 20*time.Millisecond, "wait for the first journal health sample")
	for _, id := range []int64{42, 43} {
		user := &service.User{ID: id}
		request, done, err := svc.AdmitDurableUsage(ctx, &service.APIKey{User: user})
		require.NoError(t, err)
		if id == 42 {
			ok, err := (&userRepository{sql: db}).ReserveDurableBalance(request, id, uuid.NewString(), "blocked-journal", decimal.NewFromFloat(.1), decimal.Zero, false)
			require.False(t, ok)
			require.ErrorIs(t, err, service.ErrDurableBalanceSettlementBacklog)
			require.NotErrorIs(t, err, service.ErrDurableBalanceWalletLockBusy)
		}
		hold, err := svc.ReserveInflight(request, user, nil, nil, .1)
		if id == 42 {
			require.ErrorIs(t, err, service.ErrBillingAdmissionBusy)
			require.Nil(t, hold)
		} else {
			require.NoError(t, err)
			require.NotNil(t, hold)
		}
		hold.HandlerDone()
		done()
	}
	assertProtectedBalanceState(t, db, "1", "0.225", 1, 0)
}

func TestDurableUsageSettlementBatchKeepsEveryItemOfHotTenant(t *testing.T) {
	ctx := context.Background()
	db := durableUsageTestDB(t)
	repo := &usageBillingRepository{db: db}
	const items = 128 // production SQL maximum; this is not a concurrency test
	_, err := db.Exec(`UPDATE users SET balance=10 WHERE id=42;
		INSERT INTO billing_balance_reservation_totals VALUES (42,3.2);
		INSERT INTO billing_balance_reservations (user_id,reservation_id,gateway_request_id,amount_usd)
		SELECT 42,gen_random_uuid(),'hot-'||id,.025 FROM generate_series(1,128) id`)
	require.NoError(t, err)
	rows, err := db.QueryContext(ctx, `SELECT reservation_id,gateway_request_id FROM billing_balance_reservations WHERE user_id=42 ORDER BY gateway_request_id`)
	require.NoError(t, err)
	var events []service.DurableUsageEvent
	for rows.Next() {
		cmd := service.UsageBillingCommand{UserID: 42, APIKeyID: 15, AccountID: 60, Model: "fixture-model", BalanceCost: .01, InputTokens: 10, OutputTokens: 4}
		require.NoError(t, rows.Scan(&cmd.BalanceReservationID, &cmd.RequestID))
		cmd.ExpectedUsageCost = &cmd.BalanceCost
		cmd.Normalize()
		events = append(events, service.DurableUsageEvent{Version: service.DurableUsageEventVersion, Command: cmd,
			Usage: service.UsageLog{UserID: 42, APIKeyID: 15, AccountID: 60, RequestID: cmd.RequestID, Model: cmd.Model,
				InputTokens: 10, OutputTokens: 4, ActualCost: .01, TotalCost: .01, CreatedAt: time.Now()}})
	}
	require.NoError(t, rows.Err())
	require.NoError(t, rows.Close())
	require.Len(t, events, items)
	outcomes, err := repo.EnqueueDurableUsageBatch(ctx, events)
	require.NoError(t, err)
	require.Len(t, outcomes, items)
	for _, err := range outcomes {
		require.NoError(t, err)
	}
	batch, err := repo.SettleDurableUsageBatch(ctx, items)
	require.NoError(t, err)
	require.Equal(t, items, batch.Processed)
	require.Len(t, batch.Applied, items)
	assertProtectedBalanceState(t, db, "8.72", "0", 0, items)
	var count int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM usage_logs WHERE user_id=42`).Scan(&count))
	require.Equal(t, items, count)
}

func TestDurableUsageSettlementBatchedQuarantineLeavesHoldsAndOrdinaryJobsSeparate(t *testing.T) {
	ctx := context.Background()
	db := durableUsageTestDB(t)
	r := &usageBillingRepository{db: db}
	malformed := makeDurableUsageEvent(t, db, "malformed", 42, .1)
	missing := makeDurableUsageEvent(t, db, "missing", 42, .1)
	valid := makeDurableUsageEvent(t, db, "valid", 42, .2)
	outcomes, err := r.EnqueueDurableUsageBatch(ctx, []service.DurableUsageEvent{malformed, missing, valid})
	require.NoError(t, err)
	require.Equal(t, []error{nil, nil, nil}, outcomes)
	_, err = db.Exec(`UPDATE billing_usage_settlement_jobs SET payload='{}'::jsonb WHERE request_id='malformed'`)
	require.NoError(t, err)
	// Simulate inconsistent fixture data without changing the production
	// recovery path: the worker must not invent a hold for this job.
	require.NoError(t, (&userRepository{sql: db}).ReleaseDurableBalance(ctx, 42, missing.Command.BalanceReservationID))
	batch, err := r.SettleDurableUsageBatch(ctx, 16)
	require.NoError(t, err)
	require.Equal(t, 3, batch.Processed)
	require.Equal(t, 2, batch.Quarantined)
	require.Len(t, batch.Applied, 1)
	assertProtectedBalanceState(t, db, "0.8", "0.125", 1, 1)
	var reasons string
	require.NoError(t, db.QueryRow(`SELECT string_agg(request_id||':'||review_reason, ',' ORDER BY request_id) FROM billing_usage_settlement_jobs`).Scan(&reasons))
	require.Equal(t, "malformed:invalid_payload,missing:reservation_missing", reasons)
}

func TestDurableUsageSettlementDequeueCountMismatchCannotCommitMoney(t *testing.T) {
	ctx := context.Background()
	db := durableUsageTestDB(t)
	r := &usageBillingRepository{db: db}
	e := makeDurableUsageEvent(t, db, "blocked-delete", 42, .2)
	require.NoError(t, r.EnqueueDurableUsage(ctx, e))
	_, err := db.Exec(`CREATE FUNCTION suppress_test_dequeue() RETURNS trigger LANGUAGE plpgsql AS $$
    BEGIN RETURN NULL; END $$;
    CREATE TRIGGER no_dequeue BEFORE DELETE ON billing_usage_settlement_jobs
    FOR EACH ROW EXECUTE FUNCTION suppress_test_dequeue()`)
	require.NoError(t, err)
	_, err = r.SettleDurableUsageBatch(ctx, 16)
	require.ErrorContains(t, err, "dequeue affected unexpected rows")
	assertProtectedBalanceState(t, db, "1", "0.225", 1, 0)
	var n int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM usage_logs`).Scan(&n))
	require.Zero(t, n)
	_, err = db.Exec(`DROP TRIGGER no_dequeue ON billing_usage_settlement_jobs;
    UPDATE billing_usage_settlement_jobs SET available_at=now()`)
	require.NoError(t, err)
	batch, err := r.SettleDurableUsageBatch(ctx, 16)
	require.NoError(t, err)
	require.Len(t, batch.Applied, 1)
	assertProtectedBalanceState(t, db, "0.8", "0", 0, 1)
}

func TestDurableUsageSettlementFinalHoldReleaseErrorRollsBackDequeue(t *testing.T) {
	ctx := context.Background()
	db := durableUsageTestDB(t)
	r := &usageBillingRepository{db: db}
	event := makeDurableUsageEvent(t, db, "cannot-release", 42, .2)
	require.NoError(t, r.EnqueueDurableUsage(ctx, event))
	// The held balance is valid before settlement; forbid only the write
	// which would release the last hold as an injected integrity failure.
	_, err := db.Exec(`ALTER TABLE billing_balance_reservation_totals
	ADD CONSTRAINT test_refuse_final_release CHECK (reserved_usd > 0)`)
	require.NoError(t, err)
	batch, err := r.SettleDurableUsageBatch(ctx, 16)
	require.NoError(t, err)
	require.Equal(t, 1, batch.Processed)
	require.Equal(t, 1, batch.Quarantined)
	require.Empty(t, batch.Applied)
	assertProtectedBalanceState(t, db, "1", "0.225", 1, 0)
	var request, reason string
	require.NoError(t, db.QueryRow(`SELECT request_id,review_reason FROM billing_usage_settlement_jobs`).Scan(&request, &reason))
	require.Equal(t, "cannot-release", request)
	require.Equal(t, "projection_or_data_conflict", reason)
	var logged int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM usage_logs`).Scan(&logged))
	require.Zero(t, logged)
}

func TestDurableUsageSettlementDoesNotHoldWalletLockDuringUsageWrite(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	db := durableUsageTestDB(t)
	r := &usageBillingRepository{db: db}
	event := makeDurableUsageEvent(t, db, "projection-locked", 42, .2)
	require.NoError(t, r.EnqueueDurableUsage(ctx, event))
	_, err := db.ExecContext(ctx, `CREATE FUNCTION block_test_usage_write() RETURNS trigger LANGUAGE plpgsql AS $$
	BEGIN PERFORM pg_advisory_xact_lock(91842157); RETURN NEW; END $$;
	CREATE TRIGGER block_projection BEFORE INSERT ON usage_logs
	FOR EACH ROW EXECUTE FUNCTION block_test_usage_write()`)
	require.NoError(t, err)
	blocked, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = blocked.Rollback() }()
	_, err = blocked.ExecContext(ctx, `SELECT pg_advisory_xact_lock(91842157)`)
	require.NoError(t, err)
	finished := make(chan struct{})
	var settledErr error
	go func() {
		defer close(finished)
		_, settledErr = r.SettleDurableUsageBatch(ctx, 64)
	}()
	defer func() {
		// Also unblock and join the settler on a failed assertion (including red).
		_ = blocked.Rollback()
		<-finished
	}()
	require.Eventually(t, func() bool {
		var waiting bool
		err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pg_locks
		WHERE locktype='advisory' AND classid=0 AND objid=91842157 AND NOT granted)`).Scan(&waiting)
		return err == nil && waiting
	}, 2*time.Second, 10*time.Millisecond, "settlement must reach a blocked usage insert")
	assertProtectedBalanceState(t, db, "1", "0.225", 1, 0)

	users := &userRepository{sql: db}
	newHold := service.DurableBalanceBatchItem{ReservationID: uuid.NewString(), Amount: decimal.RequireFromString(".1")}
	decisions, err := users.ReserveDurableBalanceBatch(ctx, 42, decimal.Zero, []service.DurableBalanceBatchItem{newHold})
	require.NoError(t, err, "an unrelated slow projection must not occupy the wallet admission lock")
	require.Equal(t, []service.DurableBalanceBatchDecision{service.DurableBalanceBatchAdmitted}, decisions)
	assertProtectedBalanceState(t, db, "1", "0.325", 2, 0)
	require.NoError(t, blocked.Rollback())
	<-finished
	require.NoError(t, settledErr)
	assertProtectedBalanceState(t, db, "0.8", "0.1", 1, 1)
}

func TestDurableUsageSettlementCanServePeerWhenHotUserLocked(t *testing.T) {
	for _, tc := range []struct {
		name      string
		hot, peer int64
	}{
		{name: "forward", hot: 42, peer: 43},
		{name: "wrap", hot: 43, peer: 42},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			db := durableUsageTestDB(t)
			r := &usageBillingRepository{db: db}
			r.usageSettlementCursor.Store(tc.hot - 1)
			hot := makeDurableUsageEvent(t, db, "hot", tc.hot, .1)
			peer := makeDurableUsageEvent(t, db, "peer", tc.peer, .1)
			require.NoError(t, r.EnqueueDurableUsage(ctx, hot))
			require.NoError(t, r.EnqueueDurableUsage(ctx, peer))
			held, err := db.BeginTx(ctx, nil)
			require.NoError(t, err)
			defer func() { _ = held.Rollback() }()
			_, err = held.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('billing-usage-settlement:' || $1::bigint::text,0))`, tc.hot)
			require.NoError(t, err)

			first, err := r.SettleDurableUsageBatch(ctx, 64)
			require.NoError(t, err)
			require.Len(t, first.Applied, 1, "one locked tenant must not put the worker to sleep while a peer is ready")
			require.False(t, first.Busy)
			require.Equal(t, tc.peer, first.Applied[0].Command.UserID)
			// Do not write or release the busy wallet's job when no peer remains.
			busy, err := r.SettleDurableUsageBatch(ctx, 64)
			require.NoError(t, err)
			require.True(t, busy.Busy)
			require.Zero(t, busy.Processed)
			var intact bool
			require.NoError(t, db.QueryRowContext(ctx, `SELECT
 (SELECT balance=1 FROM users WHERE id=$1) AND
 (SELECT reserved_usd=.125 FROM billing_balance_reservation_totals WHERE user_id=$1) AND
 (SELECT count(*)=1 AND sum(amount_usd)=.125 FROM billing_balance_reservations WHERE user_id=$1) AND
 (SELECT count(*)=1 FROM billing_usage_settlement_jobs WHERE user_id=$1)`, tc.hot).Scan(&intact))
			require.True(t, intact, "busy wallet has not been charged or released")
			require.NoError(t, held.Rollback())
			last, err := r.SettleDurableUsageBatch(ctx, 64)
			require.NoError(t, err)
			require.Len(t, last.Applied, 1)
			require.Equal(t, tc.hot, last.Applied[0].Command.UserID)
			assertProtectedBalanceState(t, db, "0.9", "0", 0, 2)
		})
	}
}

func TestDurableUsageSettlementBoundsBusyTenantLookahead(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	db := durableUsageTestDB(t)
	r := &usageBillingRepository{db: db}
	_, err := db.ExecContext(ctx, `INSERT INTO users(id,balance) VALUES (44,1)`)
	require.NoError(t, err)
	for _, id := range []int64{42, 43, 44} {
		request := "ready-" + strconv.FormatInt(id, 10)
		require.NoError(t, r.EnqueueDurableUsage(ctx, makeDurableUsageEvent(t, db, request, id, .1)))
	}
	held, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = held.Rollback() }()
	_, err = held.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('billing-usage-settlement:42',0)),
 pg_advisory_xact_lock(hashtextextended('billing-usage-settlement:43',0))`)
	require.NoError(t, err)

	busy, err := r.SettleDurableUsageBatch(ctx, 64)
	require.NoError(t, err)
	require.True(t, busy.Busy)
	require.Zero(t, busy.Processed, "do not scan all ready tenants under contention")
	assertProtectedBalanceState(t, db, "1", "0.125", 1, 0)
	peer, err := r.SettleDurableUsageBatch(ctx, 64)
	require.NoError(t, err)
	require.Len(t, peer.Applied, 1, "resume after the last attempted tenant on the next poll")
	require.EqualValues(t, 44, peer.Applied[0].Command.UserID)
	require.NoError(t, held.Rollback())
	for _, id := range []int64{42, 43} {
		last, err := r.SettleDurableUsageBatch(ctx, 64)
		require.NoError(t, err)
		require.Len(t, last.Applied, 1)
		require.Equal(t, id, last.Applied[0].Command.UserID)
	}
	assertProtectedBalanceState(t, db, "0.9", "0", 0, 3)
}
