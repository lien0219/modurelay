package repository

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func holdBatchItem(value string) service.DurableBalanceBatchItem {
	return service.DurableBalanceBatchItem{ReservationID: uuid.NewString(), GatewayRequestID: `fixture-"quoted,\value"`, Amount: decimal.RequireFromString(value)}
}

func TestProtectedBalanceBatchUsesSameMoneyAndDedupAsSingleReservations(t *testing.T) {
	ctx := context.Background()
	db := durableReservationTestDB(t)
	r := &userRepository{sql: db}
	prior := holdBatchItem("0.2")
	ok, err := r.ReserveDurableBalance(ctx, 42, prior.ReservationID, prior.GatewayRequestID, prior.Amount, decimal.Zero, false)
	require.NoError(t, err)
	require.True(t, ok)
	first, oversized, last := holdBatchItem("0.5"), holdBatchItem("0.6"), holdBatchItem("0.3")
	result, err := r.ReserveDurableBalanceBatch(ctx, 42, decimal.Zero, []service.DurableBalanceBatchItem{first, oversized, last})
	require.NoError(t, err)
	require.Equal(t, []service.DurableBalanceBatchDecision{service.DurableBalanceBatchAdmitted, service.DurableBalanceBatchInsufficient, service.DurableBalanceBatchAdmitted}, result)
	assertProtectedBalanceState(t, db, "1", "1", 3, 0)
	var req string
	require.NoError(t, db.QueryRow(`SELECT gateway_request_id FROM billing_balance_reservations WHERE user_id=42 AND reservation_id=$1`, first.ReservationID).Scan(&req))
	require.Equal(t, first.GatewayRequestID, req)

	// Confirmed, never-dispatched releases are idempotent. The other member
	// uses the existing debit/dedup transaction, not a second accounting path.
	ids := []string{prior.ReservationID, last.ReservationID}
	require.NoError(t, r.ReleaseDurableBalanceBatch(ctx, 42, ids))
	require.NoError(t, r.ReleaseDurableBalanceBatch(ctx, 42, ids))
	billing := &usageBillingRepository{db: db}
	cmd := &service.UsageBillingCommand{UserID: 42, APIKeyID: 15, RequestID: "batch-test-charge", BalanceCost: .4, BalanceReservationID: first.ReservationID}
	settled, err := billing.Apply(ctx, cmd)
	require.NoError(t, err)
	require.True(t, settled.Applied)
	settled, err = billing.Apply(ctx, cmd)
	require.NoError(t, err)
	require.False(t, settled.Applied)
	assertProtectedBalanceState(t, db, "0.6", "0", 0, 1)
}

func TestProtectedBalanceBatchRollsBackEveryHoldOnInsertFailure(t *testing.T) {
	ctx := context.Background()
	db := durableReservationTestDB(t)
	r := &userRepository{sql: db}
	prior := holdBatchItem("0.1")
	ok, err := r.ReserveDurableBalance(ctx, 42, prior.ReservationID, prior.GatewayRequestID, prior.Amount, decimal.Zero, false)
	require.NoError(t, err)
	require.True(t, ok)
	result, err := r.ReserveDurableBalanceBatch(ctx, 42, decimal.Zero, []service.DurableBalanceBatchItem{holdBatchItem("0.2"), prior, holdBatchItem("0.3")})
	require.Error(t, err)
	require.Nil(t, result, "no partial decisions survive a failed transaction")
	assertProtectedBalanceState(t, db, "1", "0.1", 1, 0)
}

func TestProtectedBalanceBatchConcurrentWithSingleCreatesStillRespectsWallet(t *testing.T) {
	db := durableReservationTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	const workers = 12
	start := make(chan struct{})
	failures := make(chan error, workers)
	var wg sync.WaitGroup
	var allowed atomic.Int64
	for i := range workers {
		wg.Go(func() {
			r := &userRepository{sql: db}
			items := []service.DurableBalanceBatchItem{holdBatchItem("0.07"), holdBatchItem("0.07"), holdBatchItem("0.07")}
			<-start
			for ctx.Err() == nil {
				if i%2 == 0 {
					found, err := r.ReserveDurableBalance(ctx, 42, items[0].ReservationID, items[0].GatewayRequestID, items[0].Amount, decimal.Zero, false)
					if errors.Is(err, service.ErrBillingAdmissionBusy) {
						time.Sleep(time.Millisecond)
						continue
					}
					if found {
						allowed.Add(1)
					}
					failures <- err
					return
				}
				decisions, err := r.ReserveDurableBalanceBatch(ctx, 42, decimal.Zero, items)
				if errors.Is(err, service.ErrBillingAdmissionBusy) {
					time.Sleep(time.Millisecond)
					continue
				}
				for _, decision := range decisions {
					if decision == service.DurableBalanceBatchAdmitted {
						allowed.Add(1)
					}
				}
				failures <- err
				return
			}
			failures <- ctx.Err()
		})
	}
	close(start)
	wg.Wait()
	close(failures)
	for err := range failures {
		require.NoError(t, err)
	}
	require.EqualValues(t, 14, allowed.Load())
	assertProtectedBalanceState(t, db, "1", "0.98", 14, 0)
}

func TestProtectedBalanceBatchBacklogRespectsEachRequestAndLockBudget(t *testing.T) {
	db := durableUsageTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	r := &userRepository{sql: db}
	job := makeDurableUsageEvent(t, db, "old", 42, .2)
	journal := &usageBillingRepository{db: db}
	require.NoError(t, journal.EnqueueDurableUsage(ctx, job))
	_, err := db.ExecContext(ctx, `UPDATE billing_usage_settlement_jobs SET created_at=now()-interval '2 minutes'`)
	require.NoError(t, err)
	enrolled, nonenrolled := holdBatchItem("0.1"), holdBatchItem("0.1")
	enrolled.MaxPendingAgeSeconds = 5
	decisions, err := r.ReserveDurableBalanceBatch(ctx, 42, decimal.Zero, []service.DurableBalanceBatchItem{enrolled, nonenrolled})
	require.NoError(t, err)
	require.Equal(t, []service.DurableBalanceBatchDecision{service.DurableBalanceBatchBusy, service.DurableBalanceBatchAdmitted}, decisions)
	assertProtectedBalanceState(t, db, "1", "0.325", 2, 0)

	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(`+billingBalanceHoldLock+`)`, 42)
	require.NoError(t, err)
	_, err = r.ReserveDurableBalanceBatch(ctx, 42, decimal.Zero, []service.DurableBalanceBatchItem{holdBatchItem("0.1")})
	require.ErrorIs(t, err, service.ErrBillingAdmissionBusy, "lock contention must not look like a dependency failure")
	require.ErrorIs(t, err, service.ErrDurableBalanceWalletLockBusy)
	peer, err := r.ReserveDurableBalanceBatch(ctx, 43, decimal.Zero, []service.DurableBalanceBatchItem{holdBatchItem("0.1")})
	require.NoError(t, err)
	require.Equal(t, []service.DurableBalanceBatchDecision{service.DurableBalanceBatchAdmitted}, peer)
	assertProtectedBalanceState(t, db, "1", "0.325", 2, 0)
}

func TestProtectedBalanceBatchSelectedServiceRetainsJournalEvidenceAcrossStop(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	db := durableUsageTestDB(t)
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	users := NewUserRepository(client, db)
	cfg := &config.Config{Deployment: config.DeploymentConfig{Profile: config.DeploymentProfileCluster}, RunMode: config.RunModeStandard}
	cfg.Database.MaxOpenConns = 16
	cfg.Gateway.Admission = config.GatewayAdmissionConfig{Enabled: true, ReservedUserID: 42, InstanceReservedLimit: 32}
	cfg.Billing.InflightReservation = config.InflightReservationConfig{Enabled: true, EnforceBalanceLimitOnFirstReservation: true, ReservedUserBatchEnabled: true}
	a := service.NewBillingCacheService(nil, users, nil, nil, nil, nil, cfg, nil)
	t.Cleanup(a.Stop)
	ctx = context.WithValue(ctx, ctxkey.RequestID, "batched-gateway-request")
	user := &service.User{ID: 42}
	require.NoError(t, a.CheckBillingEligibility(ctx, user, nil, nil, nil, ""))
	hold, err := a.ReserveInflight(ctx, user, nil, nil, .8)
	require.NoError(t, err)
	require.True(t, hold.IsDurableBalance())
	service.MarkInflightBalanceDispatched(service.WithInflightReservation(ctx, hold))
	hold.HandlerDone()
	var holdID string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT reservation_id FROM billing_balance_reservations WHERE user_id=42 AND gateway_request_id='batched-gateway-request'`).Scan(&holdID))
	producer := &usageBillingRepository{db: db}
	cost := .6
	cmd := service.UsageBillingCommand{UserID: 42, APIKeyID: 15, AccountID: 60, Model: "fixture-model", RequestID: "batch-provider-settlement", InputTokens: 10, OutputTokens: 4, BalanceCost: cost, BalanceReservationID: holdID, ExpectedUsageCost: &cost}
	cmd.Normalize()
	event := service.DurableUsageEvent{Version: service.DurableUsageEventVersion, Command: cmd,
		Usage: service.UsageLog{UserID: 42, APIKeyID: 15, AccountID: 60, Model: cmd.Model, RequestID: cmd.RequestID, InputTokens: 10, OutputTokens: 4, ActualCost: cost, TotalCost: cost, CreatedAt: time.Now()},
	}
	require.NoError(t, producer.EnqueueDurableUsage(ctx, event))
	a.Stop()
	assertProtectedBalanceState(t, db, "1", "0.8", 1, 0)

	// An instance without the batch flag can still take over: no lease,
	// shared memory, handler context or special settlement protocol needed.
	consumer := &usageBillingRepository{db: db}
	batch, err := consumer.SettleDurableUsageBatch(context.Background(), 16)
	require.NoError(t, err)
	require.Len(t, batch.Applied, 1)
	batch, err = consumer.SettleDurableUsageBatch(context.Background(), 16)
	require.NoError(t, err)
	require.Zero(t, batch.Processed)
	assertProtectedBalanceState(t, db, "0.4", "0", 0, 1)
	ordinary := newProtectedBalanceService(t, db, nil)
	next, err := ordinary.ReserveInflight(ctx, user, nil, nil, .4)
	require.NoError(t, err)
	next.HandlerDone()
	assertProtectedBalanceState(t, db, "0.4", "0", 0, 1)
}

func TestProtectedBalanceBatchRequiresEveryPlannedHoldToBePersisted(t *testing.T) {
	ctx := context.Background()
	db := durableReservationTestDB(t)
	_, err := db.Exec(`CREATE FUNCTION suppress_test_hold() RETURNS trigger LANGUAGE plpgsql AS $$
    BEGIN IF NEW.amount_usd=0.2 THEN RETURN NULL; END IF; RETURN NEW; END $$;
    CREATE TRIGGER no_hold BEFORE INSERT ON billing_balance_reservations
    FOR EACH ROW EXECUTE FUNCTION suppress_test_hold()`)
	require.NoError(t, err)
	r := &userRepository{sql: db}
	results, err := r.ReserveDurableBalanceBatch(ctx, 42, decimal.Zero, []service.DurableBalanceBatchItem{holdBatchItem("0.1"), holdBatchItem("0.2")})
	require.Nil(t, results)
	require.ErrorContains(t, err, "inconsistent durable balance batch decisions or holds")
	var holds, totals int
	require.NoError(t, db.QueryRow(`SELECT (SELECT count(*) FROM billing_balance_reservations),(SELECT count(*) FROM billing_balance_reservation_totals)`).Scan(&holds, &totals))
	require.Zero(t, holds, "a successful sibling hold cannot commit separately")
	require.Zero(t, totals, "the aggregate must roll back with every sibling hold")
}

func TestProtectedBalanceBatchDoesNotSpendInvalidNumericWallet(t *testing.T) {
	ctx := context.Background()
	db := durableReservationTestDB(t)
	_, err := db.Exec(`UPDATE users SET balance='NaN'::numeric WHERE id=42`)
	require.NoError(t, err)
	r := &userRepository{sql: db}
	results, err := r.ReserveDurableBalanceBatch(ctx, 42, decimal.Zero, []service.DurableBalanceBatchItem{holdBatchItem("0.1")})
	require.Nil(t, results)
	require.ErrorContains(t, err, "invalid durable balance or reservation total")
	var holds int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM billing_balance_reservations`).Scan(&holds))
	require.Zero(t, holds)
}

// Keep the wallet locked across five real PostgreSQL lock timeouts. Release
// only after the repository has rolled back the last failed transaction.
type unlockAfterBatchMiss struct {
	*userRepository
	blocker  *sql.Tx
	attempts atomic.Int64
}

func (r *unlockAfterBatchMiss) ReserveDurableBalanceBatch(ctx context.Context, userID int64, minimum decimal.Decimal, items []service.DurableBalanceBatchItem) ([]service.DurableBalanceBatchDecision, error) {
	attempt := r.attempts.Add(1)
	decisions, err := r.userRepository.ReserveDurableBalanceBatch(ctx, userID, minimum, items)
	if attempt == 5 && err == service.ErrDurableBalanceWalletLockBusy {
		if rollbackErr := r.blocker.Rollback(); rollbackErr != nil {
			return nil, rollbackErr
		}
	}
	return decisions, err
}

func TestProtectedBalanceBatchRetriesRealWalletLockWithoutDuplicateHolds(t *testing.T) {
	db := durableReservationTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	blocker, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = blocker.Rollback() }()
	_, err = blocker.ExecContext(ctx, `SELECT pg_advisory_xact_lock(`+billingBalanceHoldLock+`)`, 42)
	require.NoError(t, err)
	repo := &unlockAfterBatchMiss{userRepository: &userRepository{sql: db}, blocker: blocker}
	cfg := &config.Config{Deployment: config.DeploymentConfig{Profile: config.DeploymentProfileCluster}, RunMode: config.RunModeStandard}
	cfg.Database.MaxOpenConns = 16
	cfg.Gateway.Admission = config.GatewayAdmissionConfig{Enabled: true, ReservedUserID: 42, InstanceReservedLimit: 4}
	cfg.Billing.InflightReservation = config.InflightReservationConfig{Enabled: true, EnforceBalanceLimitOnFirstReservation: true, ReservedUserBatchEnabled: true}
	svc := service.NewBillingCacheService(nil, repo, nil, nil, nil, nil, cfg, nil)
	defer svc.Stop()
	const requestID = "real-batch-lock-recovery"
	hold, err := svc.ReserveInflight(context.WithValue(ctx, ctxkey.RequestID, requestID), &service.User{ID: 42}, nil, nil, .3)
	require.NoError(t, err)
	require.True(t, hold.IsDurableBalance())
	require.EqualValues(t, 6, repo.attempts.Load())
	assertProtectedBalanceState(t, db, "1", "0.3", 1, 0)
	var request string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT gateway_request_id FROM billing_balance_reservations WHERE user_id=42`).Scan(&request))
	require.Equal(t, requestID, request)
	hold.HandlerDone() // confirmed never sent upstream
	assertProtectedBalanceState(t, db, "1", "0", 0, 0)
}

func TestProtectedBalanceBatchAppliesTransactionLocalWalletSettingsPostgres(t *testing.T) {
	db := durableReservationTestDB(t)
	db.SetMaxOpenConns(1) // use the same session for the defaults and the reservation
	ctx := t.Context()
	_, err := db.ExecContext(ctx, `SET synchronous_commit = remote_apply; SET lock_timeout = '1s';
 CREATE FUNCTION check_wallet_settings() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN
   IF current_setting('synchronous_commit') <> 'on' OR current_setting('lock_timeout') <> '20ms' THEN
     RAISE EXCEPTION 'reservation lost its transaction-local settings';
   END IF;
   RETURN NEW;
 END $$;
 CREATE TRIGGER check_wallet_settings BEFORE INSERT ON billing_balance_reservations
 FOR EACH ROW EXECUTE FUNCTION check_wallet_settings()`)
	require.NoError(t, err)
	r := &userRepository{sql: db}
	items := []service.DurableBalanceBatchItem{holdBatchItem("0.1"), holdBatchItem("0.2")}
	decisions, err := r.ReserveDurableBalanceBatch(ctx, 42, decimal.Zero, items)
	require.NoError(t, err)
	require.Equal(t, []service.DurableBalanceBatchDecision{service.DurableBalanceBatchAdmitted, service.DurableBalanceBatchAdmitted}, decisions)
	var commit, lock string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT current_setting('synchronous_commit'),current_setting('lock_timeout')`).Scan(&commit, &lock))
	require.Equal(t, "remote_apply", commit)
	require.Equal(t, "1s", lock)
	assertProtectedBalanceState(t, db, "1", "0.3", 2, 0)
}

func TestProtectedBalanceAdaptiveBatchAtBoundNeverOverdraws(t *testing.T) {
	ctx := t.Context()
	db := durableReservationTestDB(t)
	r := &userRepository{sql: db}
	items := make([]service.DurableBalanceBatchItem, 128)
	for i := range items {
		items[i] = holdBatchItem("0.01")
	}
	decisions, err := r.ReserveDurableBalanceBatch(ctx, 42, decimal.Zero, items)
	require.NoError(t, err)
	require.Len(t, decisions, len(items))
	ids := make([]string, len(items))
	for i, decision := range decisions {
		want := service.DurableBalanceBatchInsufficient
		if i < 100 {
			want = service.DurableBalanceBatchAdmitted
		}
		require.Equal(t, want, decision)
		ids[i] = items[i].ReservationID
	}
	assertProtectedBalanceState(t, db, "1", "1", 100, 0)
	// No credit for the entries that never acquired a hold or a second release.
	for range 2 {
		require.NoError(t, r.ReleaseDurableBalanceBatch(ctx, 42, ids))
		assertProtectedBalanceState(t, db, "1", "0", 0, 0)
	}
	_, err = r.ReserveDurableBalanceBatch(ctx, 42, decimal.Zero, append(items, holdBatchItem("0.01")))
	require.Error(t, err)
}
