//go:build integration || activity_postgres

package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

// The probe uses another real connection: qualification must run before this
// redemption owns users' update lock, otherwise a winning draw has reverse order.
type activityOrderedQualifier struct {
	repo    *activityRepository
	db      *sql.DB
	locked  chan struct{}
	release <-chan struct{}
}

func (q *activityOrderedQualifier) GrantBalanceRedeemQualificationTx(ctx context.Context, executor service.ActivityTxExecutor, input service.BalanceRedeemQualificationInput) (int, error) {
	probe, err := q.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	// NO KEY UPDATE matches the balance update lock and remains compatible with
	// the legitimate KEY SHARE taken by redeem_codes.used_by's foreign key.
	_, err = probe.ExecContext(ctx, "SELECT id FROM users WHERE id = $1 FOR NO KEY UPDATE NOWAIT", input.UserID)
	_ = probe.Rollback()
	if err != nil {
		return 0, fmt.Errorf("qualification attempted after user balance was locked: %w", err)
	}
	granted, err := q.repo.GrantBalanceRedeemQualificationTx(ctx, executor, input)
	if err != nil {
		return 0, err
	}
	if q.locked != nil {
		close(q.locked)
		select {
		case <-q.release:
		case <-ctx.Done():
			return 0, ctx.Err()
		}
	}
	return granted, nil
}

type activityFailingBalanceUserRepo struct{ service.UserRepository }

func (r activityFailingBalanceUserRepo) UpdateBalance(context.Context, int64, float64) error {
	return errors.New("injected balance write failure")
}

func TestActivityPostgresRedeemAndWinningDrawLockOrder(t *testing.T) {
	db := activityUSDPostgresDB(t, false)
	s := activityUSDLiveServices(t, db)
	s.config(t, "50", 0, 0)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	userID := activityUSDUser(t, db)
	_, err := s.redeem.Redeem(ctx, userID, s.code(t, 50, service.RedeemTypeBalance))
	require.NoError(t, err)
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	users := NewUserRepository(client, db)
	locked, release := make(chan struct{}), make(chan struct{})
	releaseLock := sync.OnceFunc(func() { close(release) })
	defer releaseLock()
	qualifier := &activityOrderedQualifier{repo: s.repo, db: db, locked: locked, release: release}
	redeem := service.NewRedeemService(NewRedeemCodeRepository(client), users, nil, nil, nil, client, nil, nil, qualifier)
	code := s.code(t, 50, service.RedeemTypeBalance)
	redeemDone := make(chan error, 1)
	go func() { _, err := redeem.Redeem(ctx, userID, code); redeemDone <- err }()
	select {
	case <-locked:
	case err := <-redeemDone:
		require.NoError(t, err, "redemption must lock activity before balance")
		return
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	drawDone := make(chan error, 1)
	go func() {
		_, err := s.repo.DrawLottery(ctx, userID, "recharge-lottery", "concurrent-redeem-draw-01", 0, time.Now())
		drawDone <- err
	}()
	require.Eventually(t, func() bool {
		var waiting bool
		err := db.QueryRowContext(ctx, `SELECT EXISTS (
SELECT 1 FROM pg_stat_activity WHERE datname=current_database()
AND pid<>pg_backend_pid() AND wait_event_type='Lock'
AND query LIKE '%FROM activities WHERE slug%FOR UPDATE%')`).Scan(&waiting)
		return err == nil && waiting
	}, 3*time.Second, 10*time.Millisecond, "draw must actually overlap and wait for the redemption's activity lock")
	releaseLock()
	require.NoError(t, <-redeemDone)
	require.NoError(t, <-drawDone)
	s.balance(t, userID, 101)
	s.participation(t, userID, "100", 1, 1)
	s.sources(t, userID, 2)
	var count int
	require.NoError(t, db.QueryRow("SELECT COUNT(*) FROM activity_reward_ledger WHERE user_id=$1", userID).Scan(&count))
	require.Equal(t, 1, count, "one winning draw must credit one reward")

	t.Run("balance write failure rolls back code and qualification", func(t *testing.T) {
		other := activityUSDUser(t, db)
		code := s.code(t, 50, service.RedeemTypeBalance)
		failing := service.NewRedeemService(NewRedeemCodeRepository(client), activityFailingBalanceUserRepo{users}, nil, nil, nil, client, nil, nil, s.repo)
		_, err := failing.Redeem(ctx, other, code)
		require.ErrorContains(t, err, "injected balance write failure")
		s.balance(t, other, 0)
		s.sources(t, other, 0)
		var status string
		require.NoError(t, db.QueryRow("SELECT status FROM redeem_codes WHERE code=$1", code).Scan(&status))
		require.Equal(t, service.StatusUnused, status)
	})
	t.Run("different users can redeem and draw concurrently", func(t *testing.T) {
		var actions []func() error
		for range 2 {
			id := activityUSDUser(t, db)
			_, err := s.redeem.Redeem(ctx, id, s.code(t, 50, service.RedeemTypeBalance))
			require.NoError(t, err)
			code := s.code(t, 50, service.RedeemTypeBalance)
			actions = append(actions, func() error { _, err := s.redeem.Redeem(ctx, id, code); return err }, func() error {
				_, err := s.repo.DrawLottery(ctx, id, "recharge-lottery", fmt.Sprintf("parallel-user-%d-draw", id), 0, time.Now())
				return err
			})
		}
		start := make(chan struct{})
		errs := make(chan error, len(actions))
		var ready sync.WaitGroup
		ready.Add(len(actions))
		for _, action := range actions {
			go func(f func() error) { ready.Done(); <-start; errs <- f() }(action)
		}
		ready.Wait()
		close(start)
		for range actions {
			require.NoError(t, <-errs)
		}
	})
}

func TestActivityPostgresHistoricalBenefitReplayUsesCurrentStock(t *testing.T) {
	db := activityUSDPostgresDB(t, false)
	s := activityUSDLiveServices(t, db)
	ctx := context.Background()
	_, err := db.Exec("UPDATE activities SET enabled=TRUE WHERE slug='limited-time-benefit'")
	require.NoError(t, err)
	_, err = s.repo.PublishBenefitConfig(ctx, "limited-time-benefit", service.BenefitConfigInput{Currency: "USD", RewardAmount: "3.27", TotalStock: 1, PerUserLimit: 1})
	require.NoError(t, err)
	id := activityUSDUser(t, db)
	now := time.Now().UTC()
	original, err := s.repo.ClaimBenefit(ctx, id, "limited-time-benefit", "historical-benefit-request", now.AddDate(0, 0, -1))
	require.NoError(t, err)
	require.Zero(t, original.RemainingStock)
	_, err = s.repo.PublishBenefitConfig(ctx, "limited-time-benefit", service.BenefitConfigInput{Currency: "USD", RewardAmount: "5", TotalStock: 100, PerUserLimit: 1})
	require.NoError(t, err)
	replay, err := s.repo.ClaimBenefit(ctx, id, "limited-time-benefit", "historical-benefit-request", now)
	require.NoError(t, err)
	require.Equal(t, int64(100), replay.RemainingStock, "historical success must not overwrite the current version's stock")
	require.Equal(t, original.ClaimID, replay.ClaimID)
	require.True(t, decimal.RequireFromString(original.RewardAmount).Equal(decimal.RequireFromString(replay.RewardAmount)))
	require.Equal(t, original.CreatedAt, replay.CreatedAt)
	s.balance(t, id, 3.27)
	claimed, err := s.repo.ClaimBenefit(ctx, id, "limited-time-benefit", "current-benefit-request-01", now)
	require.NoError(t, err)
	require.Equal(t, int64(99), claimed.RemainingStock)
	s.balance(t, id, 8.27)

	// An inconsistent/missing current configuration must never turn a recorded
	// success into a new award or lose that historical result.
	_, err = db.Exec("UPDATE activities SET current_config_version=999999 WHERE slug='limited-time-benefit'")
	require.NoError(t, err)
	missing, err := s.repo.ClaimBenefit(ctx, id, "limited-time-benefit", "historical-benefit-request", now)
	require.NoError(t, err)
	require.Equal(t, original.ClaimID, missing.ClaimID)
	require.Zero(t, missing.RemainingStock)
	s.balance(t, id, 8.27)
}
