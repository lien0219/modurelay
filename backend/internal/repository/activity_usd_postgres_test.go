//go:build integration || activity_postgres

package repository

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	_ "github.com/Wei-Shaw/sub2api/ent/runtime"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

const activityUSDMigration = "294_activity_currency_usd.sql"

var activityUSDSequence atomic.Int64

// These checks never read application database settings. The explicit URL must
// target the dedicated disposable database/user on a loopback port. Each test
// owns a fresh database inside that instance and removes only that database.
func activityUSDPostgresDB(t *testing.T, beforeUSD bool) *sql.DB {
	t.Helper()
	raw := os.Getenv("MODURELAY_ACTIVITY_TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("set MODURELAY_ACTIVITY_TEST_DATABASE_URL to an isolated activity_usd_test PostgreSQL")
	}
	u, err := url.Parse(raw)
	require.NoError(t, err)
	require.True(t, u.Scheme == "postgres" || u.Scheme == "postgresql")
	require.Equal(t, "127.0.0.1", u.Hostname())
	require.Equal(t, "/activity_usd_test", u.Path)
	require.NotNil(t, u.User)
	require.Equal(t, "activity_test", u.User.Username())
	port, err := strconv.Atoi(u.Port())
	require.NoError(t, err)
	require.True(t, port > 0 && port <= 65535)
	for _, key := range []string{"host", "port", "dbname", "user", "service"} {
		require.False(t, u.Query().Has(key), "connection overrides are forbidden")
	}
	admin, err := sql.Open("postgres", raw)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, admin.Close()) })
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	require.NoError(t, admin.PingContext(ctx))
	name := fmt.Sprintf("activity_usd_%d_%d", time.Now().UnixNano(), activityUSDSequence.Add(1))
	_, err = admin.ExecContext(ctx, "CREATE DATABASE "+pq.QuoteIdentifier(name))
	require.NoError(t, err)
	u.Path = "/" + name
	db, err := sql.Open("postgres", u.String())
	require.NoError(t, err)
	db.SetMaxOpenConns(12)
	t.Cleanup(func() {
		require.NoError(t, db.Close())
		_, cleanupErr := admin.Exec("DROP DATABASE " + pq.QuoteIdentifier(name) + " WITH (FORCE)")
		require.NoError(t, cleanupErr)
	})
	if beforeUSD {
		prior := fstest.MapFS{}
		files, readErr := fs.Glob(migrations.FS, "*.sql")
		require.NoError(t, readErr)
		for _, file := range files {
			if file >= "294_" {
				continue
			}
			body, readErr := migrations.FS.ReadFile(file)
			require.NoError(t, readErr)
			prior[file] = &fstest.MapFile{Data: body}
		}
		require.NoError(t, applyMigrationsFS(ctx, db, prior))
	} else {
		require.NoError(t, ApplyMigrations(ctx, db))
	}
	var version string
	require.NoError(t, db.QueryRowContext(ctx, "SHOW server_version").Scan(&version))
	t.Logf("isolated PostgreSQL %s database %s", version, name)
	return db
}

func activityUSDUser(t *testing.T, db *sql.DB) int64 {
	t.Helper()
	var id int64
	email := fmt.Sprintf("activity-usd-%d@example.test", activityUSDSequence.Add(1))
	require.NoError(t, db.QueryRow(`INSERT INTO users(email,password_hash,balance) VALUES($1,'test',0) RETURNING id`, email).Scan(&id))
	return id
}

func activityUSDOrder(t *testing.T, db *sql.DB, userID int64, amount string, paid bool) (int64, time.Time) {
	t.Helper()
	var id int64
	lease := time.Now().UTC().Truncate(time.Microsecond)
	status := service.OrderStatusRecharging
	if paid {
		status = service.OrderStatusPaid
	}
	key := fmt.Sprintf("activity-usd-%d", activityUSDSequence.Add(1))
	bonus := 0
	if amount == "30" {
		bonus = 5
	}
	require.NoError(t, db.QueryRow(`INSERT INTO payment_orders(user_id,amount,pay_amount,recharge_code,out_trade_no,status,expires_at,updated_at,bonus_amount,provider_snapshot)
VALUES($1,$2,175,$3,$3,$4,$5,$6,$7,'{"currency":"CNY"}'::jsonb) RETURNING id`, userID, amount, key, status, lease.Add(time.Hour), lease, bonus).Scan(&id))
	return id, lease
}

func activityUSDSnapshot(t *testing.T, db *sql.DB) map[string]string {
	t.Helper()
	result := map[string]string{}
	for _, table := range []string{"activities", "activity_lottery_configs", "activity_lottery_prizes", "activity_benefit_configs", "activity_lottery_qualifications", "activity_lottery_draw_accounts", "activity_lottery_draws", "activity_benefit_claims", "activity_reward_ledger", "users", "payment_orders", "redeem_codes"} {
		var rows string
		query := `SELECT COALESCE(jsonb_agg(to_jsonb(x)-'currency' ORDER BY to_jsonb(x)::text),'[]'::jsonb)::text FROM ` + pq.QuoteIdentifier(table) + ` x`
		require.NoError(t, db.QueryRow(query).Scan(&rows))
		result[table] = rows
	}
	return result
}

func activityUSDAssertTriggers(t *testing.T, db *sql.DB) {
	t.Helper()
	var count int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM pg_trigger WHERE tgname IN ('activity_lottery_configs_immutable','activity_lottery_prizes_immutable','activity_benefit_configs_immutable') AND tgenabled='O'`).Scan(&count))
	require.Equal(t, 3, count)
	for _, table := range []string{"activity_lottery_configs", "activity_lottery_prizes", "activity_benefit_configs"} {
		_, err := db.Exec(`UPDATE ` + pq.QuoteIdentifier(table) + ` SET id=id`)
		var pgErr *pq.Error
		require.ErrorAs(t, err, &pgErr)
		require.Equal(t, pq.ErrorCode("55000"), pgErr.Code, table)
	}
}

func activityUSDLegacyHistory(t *testing.T, db *sql.DB) (int64, int64, int64, int64) {
	t.Helper()
	userID := activityUSDUser(t, db)
	orderID, _ := activityUSDOrder(t, db, userID, "30", false)
	var activityID, configID, benefitID, benefitConfigID, prizeID, drawID, claimID, codeID int64
	require.NoError(t, db.QueryRow(`SELECT id FROM activities WHERE slug='recharge-lottery'`).Scan(&activityID))
	require.NoError(t, db.QueryRow(`SELECT id FROM activities WHERE slug='limited-time-benefit'`).Scan(&benefitID))
	require.NoError(t, db.QueryRow(`INSERT INTO activity_lottery_configs(activity_id,version,currency,recharge_threshold,draws_per_threshold) VALUES($1,2,'CNY',50,1) RETURNING id`, activityID).Scan(&configID))
	require.NoError(t, db.QueryRow(`INSERT INTO activity_lottery_prizes(config_id,name,amount,probability_ppm) VALUES($1,'Historical reward',2.5,1000000) RETURNING id`, configID).Scan(&prizeID))
	require.NoError(t, db.QueryRow(`INSERT INTO activity_benefit_configs(activity_id,version,currency,reward_amount,total_stock) VALUES($1,2,'CNY',3.5,10) RETURNING id`, benefitID).Scan(&benefitConfigID))
	_, err := db.Exec(`INSERT INTO activity_benefit_configs(activity_id,version,currency,reward_amount,random_min_amount,random_max_amount,total_stock) VALUES($1,3,'USD',0,0.25,2.5,10)`, benefitID)
	require.NoError(t, err)
	_, err = db.Exec(`UPDATE activities SET current_config_version=CASE WHEN id=$1 THEN 2 ELSE 3 END,enabled=TRUE`, activityID)
	require.NoError(t, err)
	require.NoError(t, db.QueryRow(`INSERT INTO redeem_codes(code,type,value,status,used_by,used_at) VALUES('history-balance','balance',20,'used',$1,NOW()) RETURNING id`, userID).Scan(&codeID))
	_, err = db.Exec(`INSERT INTO activity_lottery_qualifications(activity_id,config_id,payment_order_id,user_id,recharge_amount,currency,granted_draws,refunded_amount) VALUES($1,$2,$3,$4,30,'CNY',0,5)`, activityID, configID, orderID, userID)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO activity_lottery_qualifications(activity_id,config_id,redeem_code_id,user_id,recharge_amount,currency,granted_draws) VALUES($1,$2,$3,$4,20,'CNY',1)`, activityID, configID, codeID, userID)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO activity_lottery_draw_accounts(user_id,activity_id,granted_draws,used_draws) VALUES($1,$2,1,1)`, userID, activityID)
	require.NoError(t, err)
	require.NoError(t, db.QueryRow(`INSERT INTO activity_lottery_draws(activity_id,config_id,prize_id,user_id,request_id,random_value,prize_name,reward_amount,balance_after) VALUES($1,$2,$3,$4,'historical-draw-01',0,'Historical reward',2.5,123.45678) RETURNING id`, activityID, configID, prizeID, userID).Scan(&drawID))
	require.NoError(t, db.QueryRow(`INSERT INTO activity_benefit_claims(activity_id,config_id,user_id,request_id,reward_amount,balance_after,claim_day) VALUES($1,$2,$3,'historical-claim-01',3.5,126.95678,CURRENT_DATE) RETURNING id`, benefitID, benefitConfigID, userID).Scan(&claimID))
	_, err = db.Exec(`INSERT INTO activity_reward_ledger(user_id,activity_id,activity_type,source_type,source_id,amount,balance_after,currency,metadata) VALUES($1,$2,'recharge_lottery','lottery_draw',$3,2.5,123.45678,'CNY','{"history":"retained"}'),($1,$4,'limited_time_benefit','benefit_claim',$5,3.5,126.95678,'CNY','{}')`, userID, activityID, drawID, benefitID, claimID)
	require.NoError(t, err)
	_, err = db.Exec(`UPDATE users SET balance=126.95678 WHERE id=$1`, userID)
	require.NoError(t, err)
	return userID, activityID, configID, orderID
}

func TestActivityUSDPostgresMigrationPreservesHistory(t *testing.T) {
	db := activityUSDPostgresDB(t, true)
	_, activityID, configID, orderID := activityUSDLegacyHistory(t, db)
	before := activityUSDSnapshot(t, db)
	body, err := migrations.FS.ReadFile(activityUSDMigration)
	require.NoError(t, err)
	// A rollback must restore both data and the immutable-trigger state.
	tx, err := db.Begin()
	require.NoError(t, err)
	_, err = tx.Exec(string(body))
	require.NoError(t, err)
	require.NoError(t, tx.Rollback())
	require.Equal(t, before, activityUSDSnapshot(t, db))
	var legacyCount int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM activity_lottery_configs WHERE currency='CNY'`).Scan(&legacyCount))
	require.Positive(t, legacyCount)
	activityUSDAssertTriggers(t, db)
	require.NoError(t, ApplyMigrations(context.Background(), db))
	require.Equal(t, before, activityUSDSnapshot(t, db), "only the currency label may change")
	for _, table := range []string{"activity_lottery_configs", "activity_benefit_configs", "activity_lottery_qualifications", "activity_reward_ledger"} {
		var count, wrong int
		require.NoError(t, db.QueryRow(`SELECT COUNT(*),COUNT(*) FILTER(WHERE currency<>'USD') FROM `+pq.QuoteIdentifier(table)).Scan(&count, &wrong))
		require.Positive(t, count, table)
		require.Zero(t, wrong, table)
		var defaultValue string
		require.NoError(t, db.QueryRow(`SELECT column_default FROM information_schema.columns WHERE table_schema='public' AND table_name=$1 AND column_name='currency'`, table).Scan(&defaultValue))
		require.Contains(t, defaultValue, "USD")
	}
	var defaults int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM activities WHERE id=$1 AND current_config_version=2`, activityID).Scan(&defaults))
	require.Equal(t, 1, defaults)
	for _, query := range []string{
		fmt.Sprintf(`INSERT INTO activity_lottery_configs(activity_id,version,currency,recharge_threshold) VALUES(%d,99,'CNY',50)`, activityID),
		`INSERT INTO activity_benefit_configs(activity_id,version,currency,reward_amount,total_stock) SELECT id,99,'CNY',1,1 FROM activities WHERE slug='limited-time-benefit'`,
		fmt.Sprintf(`UPDATE activity_lottery_qualifications SET currency='CNY' WHERE payment_order_id=%d`, orderID),
		`UPDATE activity_reward_ledger SET currency='CNY'`,
	} {
		_, err := db.Exec(query)
		var pgErr *pq.Error
		require.ErrorAs(t, err, &pgErr)
		require.Equal(t, pq.ErrorCode("23514"), pgErr.Code)
	}
	activityUSDAssertTriggers(t, db)
	require.NoError(t, ApplyMigrations(context.Background(), db), "migration restart must pass checksum validation")
	require.Equal(t, before, activityUSDSnapshot(t, db))
	var retained int64
	require.NoError(t, db.QueryRow(`SELECT id FROM activity_lottery_configs WHERE activity_id=$1 AND version=2`, activityID).Scan(&retained))
	require.Equal(t, configID, retained)
}

func TestActivityUSDPostgresUnexpectedCurrencyAbortsMigration(t *testing.T) {
	db := activityUSDPostgresDB(t, true)
	activityUSDLegacyHistory(t, db)
	_, err := db.Exec(`UPDATE activity_lottery_qualifications SET currency='EUR'`)
	require.NoError(t, err)
	before := activityUSDSnapshot(t, db)
	err = ApplyMigrations(context.Background(), db)
	require.ErrorContains(t, err, "unexpected activity currency")
	require.Equal(t, before, activityUSDSnapshot(t, db))
	var migrated int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE filename=$1`, activityUSDMigration).Scan(&migrated))
	require.Zero(t, migrated)
	activityUSDAssertTriggers(t, db)
	var currency string
	require.NoError(t, db.QueryRow(`SELECT currency FROM activity_lottery_qualifications LIMIT 1`).Scan(&currency))
	require.Equal(t, "EUR", currency)
}

type activityUSDServices struct {
	db      *sql.DB
	repo    *activityRepository
	redeem  *service.RedeemService
	payment *service.PaymentService
}

func activityUSDLiveServices(t *testing.T, db *sql.DB) *activityUSDServices {
	t.Helper()
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	users := NewUserRepository(client, db)
	repo := &activityRepository{db: db}
	activities := service.NewActivityService(repo, NewSettingRepository(client), nil, nil)
	redeem := service.NewRedeemService(NewRedeemCodeRepository(client), users, nil, nil, nil, client, nil, nil, activities)
	payments := service.NewPaymentService(client, nil, nil, redeem, nil, nil, users, nil, nil)
	payments.SetActivityService(activities)
	_, err := db.Exec(`UPDATE settings SET value='true' WHERE key='activity_center_enabled'; UPDATE activities SET enabled=TRUE WHERE slug='recharge-lottery'`)
	require.NoError(t, err)
	return &activityUSDServices{db: db, repo: repo, redeem: redeem, payment: payments}
}

func (s *activityUSDServices) config(t *testing.T, threshold string, userLimit, dailyLimit int) {
	t.Helper()
	_, err := s.repo.PublishLotteryConfig(context.Background(), "recharge-lottery", service.LotteryConfigInput{
		Currency: "USD", RechargeThreshold: threshold, DrawsPerThreshold: 1, PerUserDrawLimit: userLimit,
		DailyDrawLimit: dailyLimit, DailyLimitTimezone: "Asia/Shanghai",
		Prizes: []service.LotteryPrizeInput{{Name: "Reward", Amount: "1", ProbabilityPPM: 500000, SortOrder: 10}, {Name: "No reward", Amount: "0", ProbabilityPPM: 500000, SortOrder: 20}},
	})
	require.NoError(t, err)
}

func (s *activityUSDServices) code(t *testing.T, amount float64, codeType string) string {
	t.Helper()
	key := fmt.Sprintf("usd-code-%d", activityUSDSequence.Add(1))
	require.NoError(t, s.redeem.CreateCode(context.Background(), &service.RedeemCode{Code: key, Type: codeType, Value: amount, Status: service.StatusUnused}))
	return key
}

func (s *activityUSDServices) participation(t *testing.T, userID int64, wantRecharge string, wantAvailable, wantUsed int) {
	t.Helper()
	activity, err := s.repo.GetActivity(context.Background(), "recharge-lottery", userID, false, time.Now())
	require.NoError(t, err)
	require.NotNil(t, activity.Participation)
	require.Equal(t, wantRecharge, activity.Participation.CumulativeRechargeAmount)
	require.Equal(t, wantAvailable, activity.Participation.AvailableDraws)
	require.Equal(t, wantUsed, activity.Participation.UsedDraws)
}

func (s *activityUSDServices) sources(t *testing.T, userID int64, want int) {
	t.Helper()
	var count, nonUSD int
	require.NoError(t, s.db.QueryRow(`SELECT COUNT(*),COUNT(*) FILTER(WHERE currency<>'USD') FROM activity_lottery_qualifications WHERE user_id=$1`, userID).Scan(&count, &nonUSD))
	require.Equal(t, want, count)
	require.Zero(t, nonUSD)
}

func (s *activityUSDServices) balance(t *testing.T, userID int64, want float64) {
	t.Helper()
	var balance float64
	require.NoError(t, s.db.QueryRow(`SELECT balance FROM users WHERE id=$1`, userID).Scan(&balance))
	require.InDelta(t, want, balance, 0.000000001)
}

func TestActivityUSDPostgresRechargeRedeemAndConcurrency(t *testing.T) {
	db := activityUSDPostgresDB(t, false)
	s := activityUSDLiveServices(t, db)
	s.config(t, "50", 0, 0)
	ctx := context.Background()
	t.Run("mixed sources and payment internal redeem do not double count", func(t *testing.T) {
		userID := activityUSDUser(t, db)
		orderID, _ := activityUSDOrder(t, db, userID, "30", true)
		require.NoError(t, s.payment.ExecuteBalanceFulfillment(ctx, orderID))
		s.balance(t, userID, 30)
		s.participation(t, userID, "30", 0, 0)
		s.sources(t, userID, 1)
		code := s.code(t, 20, service.RedeemTypeBalance)
		_, err := s.redeem.Redeem(ctx, userID, code)
		require.NoError(t, err)
		s.balance(t, userID, 50)
		s.participation(t, userID, "50", 1, 0)
		s.sources(t, userID, 2)
		require.NoError(t, s.payment.ExecuteBalanceFulfillment(ctx, orderID))
		_, err = s.redeem.Redeem(ctx, userID, code)
		require.ErrorIs(t, err, service.ErrRedeemCodeUsed)
		s.balance(t, userID, 50)
		s.participation(t, userID, "50", 1, 0)
		s.sources(t, userID, 2)
	})
	for _, mode := range []string{"payments", "redeems", "mixed"} {
		t.Run("concurrent "+mode, func(t *testing.T) {
			userID := activityUSDUser(t, db)
			var actions []func() error
			for index, amount := range []float64{30, 20} {
				if mode == "payments" || mode == "mixed" && index == 0 {
					orderID, _ := activityUSDOrder(t, db, userID, strconv.FormatFloat(amount, 'f', -1, 64), true)
					actions = append(actions, func() error { return s.payment.ExecuteBalanceFulfillment(ctx, orderID) })
				} else {
					code := s.code(t, amount, service.RedeemTypeBalance)
					actions = append(actions, func() error { _, err := s.redeem.Redeem(ctx, userID, code); return err })
				}
			}
			start := make(chan struct{})
			errs := make(chan error, 2)
			var ready sync.WaitGroup
			ready.Add(2)
			for _, action := range actions {
				go func(action func() error) { ready.Done(); <-start; errs <- action() }(action)
			}
			ready.Wait()
			close(start)
			for range 2 {
				require.NoError(t, <-errs)
			}
			s.balance(t, userID, 50)
			s.participation(t, userID, "50", 1, 0)
			s.sources(t, userID, 2)
		})
	}
	t.Run("decimal amounts stay exact", func(t *testing.T) {
		s.config(t, "0.3", 0, 0)
		userID := activityUSDUser(t, db)
		orderID, _ := activityUSDOrder(t, db, userID, "0.1", true)
		require.NoError(t, s.payment.ExecuteBalanceFulfillment(ctx, orderID))
		_, err := s.redeem.Redeem(ctx, userID, s.code(t, 0.2, service.RedeemTypeBalance))
		require.NoError(t, err)
		s.balance(t, userID, 0.3)
		s.participation(t, userID, "0.3", 1, 0)
		s.config(t, "50", 0, 0)
	})
	t.Run("disabled activity does not accrue or backfill", func(t *testing.T) {
		userID := activityUSDUser(t, db)
		_, err := db.Exec(`UPDATE activities SET enabled=FALSE WHERE slug='recharge-lottery'`)
		require.NoError(t, err)
		orderID, _ := activityUSDOrder(t, db, userID, "30", true)
		require.NoError(t, s.payment.ExecuteBalanceFulfillment(ctx, orderID))
		s.sources(t, userID, 0)
		_, err = db.Exec(`UPDATE activities SET enabled=TRUE WHERE slug='recharge-lottery'`)
		require.NoError(t, err)
		_, err = s.redeem.Redeem(ctx, userID, s.code(t, 20, service.RedeemTypeBalance))
		require.NoError(t, err)
		s.balance(t, userID, 50)
		s.participation(t, userID, "20", 0, 0)
		s.sources(t, userID, 1)
	})
	t.Run("configuration remainders stay separate", func(t *testing.T) {
		userID := activityUSDUser(t, db)
		orderID, _ := activityUSDOrder(t, db, userID, "30", true)
		require.NoError(t, s.payment.ExecuteBalanceFulfillment(ctx, orderID))
		s.config(t, "50", 0, 0)
		_, err := s.redeem.Redeem(ctx, userID, s.code(t, 20, service.RedeemTypeBalance))
		require.NoError(t, err)
		s.participation(t, userID, "20", 0, 0)
		_, err = s.redeem.Redeem(ctx, userID, s.code(t, 30, service.RedeemTypeBalance))
		require.NoError(t, err)
		s.participation(t, userID, "50", 1, 0)
		s.sources(t, userID, 3)
	})
	t.Run("admin positive balance counts but reductions and concurrency do not", func(t *testing.T) {
		userID := activityUSDUser(t, db)
		_, err := s.redeem.RedeemForAdminFulfillment(ctx, userID, s.code(t, 50, service.RedeemTypeBalance))
		require.NoError(t, err)
		_, err = s.redeem.RedeemForAdminFulfillment(ctx, userID, s.code(t, -5, service.RedeemTypeBalance))
		require.NoError(t, err)
		_, err = s.redeem.Redeem(ctx, userID, s.code(t, 2, service.RedeemTypeConcurrency))
		require.NoError(t, err)
		s.balance(t, userID, 45)
		s.participation(t, userID, "50", 1, 0)
		s.sources(t, userID, 1)
	})
}

func TestActivityUSDPostgresRefundAndDrawLimits(t *testing.T) {
	db := activityUSDPostgresDB(t, false)
	s := activityUSDLiveServices(t, db)
	s.config(t, "50", 0, 0)
	ctx := context.Background()
	t.Run("partial refund repeats are idempotent", func(t *testing.T) {
		userID := activityUSDUser(t, db)
		orderID, _ := activityUSDOrder(t, db, userID, "30", true)
		require.NoError(t, s.payment.ExecuteBalanceFulfillment(ctx, orderID))
		_, err := s.redeem.Redeem(ctx, userID, s.code(t, 20, service.RedeemTypeBalance))
		require.NoError(t, err)
		s.participation(t, userID, "50", 1, 0)
		revoked, err := s.repo.RevokeRechargeQualification(ctx, orderID, "10", time.Now())
		require.NoError(t, err)
		require.Equal(t, 1, revoked)
		s.participation(t, userID, "40", 0, 0)
		revoked, err = s.repo.RevokeRechargeQualification(ctx, orderID, "10", time.Now())
		require.NoError(t, err)
		require.Zero(t, revoked)
		s.participation(t, userID, "40", 0, 0)
		revoked, err = s.repo.RevokeRechargeQualification(ctx, orderID, "30", time.Now())
		require.NoError(t, err)
		require.Zero(t, revoked)
		s.participation(t, userID, "20", 0, 0)
	})
	t.Run("consumed draws are retained without regrant after refund", func(t *testing.T) {
		userID := activityUSDUser(t, db)
		orderID, _ := activityUSDOrder(t, db, userID, "50", true)
		require.NoError(t, s.payment.ExecuteBalanceFulfillment(ctx, orderID))
		draw, err := s.repo.DrawLottery(ctx, userID, "recharge-lottery", "consumed-draw-001", 0, time.Now())
		require.NoError(t, err)
		require.Zero(t, draw.AvailableDraws)
		revoked, err := s.repo.RevokeRechargeQualification(ctx, orderID, "50", time.Now())
		require.NoError(t, err)
		require.Zero(t, revoked)
		s.participation(t, userID, "0", 0, 1)
		second, _ := activityUSDOrder(t, db, userID, "50", true)
		require.NoError(t, s.payment.ExecuteBalanceFulfillment(ctx, second))
		s.participation(t, userID, "50", 0, 1)
		third, _ := activityUSDOrder(t, db, userID, "50", true)
		require.NoError(t, s.payment.ExecuteBalanceFulfillment(ctx, third))
		s.participation(t, userID, "100", 1, 1)
	})
	t.Run("idempotent replay reports current remaining draws", func(t *testing.T) {
		userID := activityUSDUser(t, db)
		orderID, _ := activityUSDOrder(t, db, userID, "150", true)
		require.NoError(t, s.payment.ExecuteBalanceFulfillment(ctx, orderID))
		first, err := s.repo.DrawLottery(ctx, userID, "recharge-lottery", "first-replay-001", 0, time.Now())
		require.NoError(t, err)
		require.Equal(t, 2, first.AvailableDraws)
		_, err = s.repo.DrawLottery(ctx, userID, "recharge-lottery", "second-replay-001", 0, time.Now())
		require.NoError(t, err)
		replayed, err := s.repo.DrawLottery(ctx, userID, "recharge-lottery", "first-replay-001", 0, time.Now())
		require.NoError(t, err)
		require.Equal(t, first.DrawID, replayed.DrawID)
		require.Equal(t, 1, replayed.AvailableDraws)
		s.balance(t, userID, 152)
		s.config(t, "50", 2, 0)
		replayed, err = s.repo.DrawLottery(ctx, userID, "recharge-lottery", "first-replay-001", 0, time.Now())
		require.NoError(t, err)
		require.Zero(t, replayed.AvailableDraws)
		s.config(t, "50", 0, 0)
	})
	t.Run("concurrent final daily slot grants one reward", func(t *testing.T) {
		s.config(t, "50", 0, 1)
		userID := activityUSDUser(t, db)
		orderID, _ := activityUSDOrder(t, db, userID, "100", true)
		require.NoError(t, s.payment.ExecuteBalanceFulfillment(ctx, orderID))
		type result struct {
			draw    *service.LotteryDrawResult
			err     error
			request string
		}
		results := make(chan result, 2)
		start := make(chan struct{})
		for _, request := range []string{"daily-slot-first-01", "daily-slot-second-01"} {
			go func(request string) {
				<-start
				draw, err := s.repo.DrawLottery(ctx, userID, "recharge-lottery", request, 0, time.Now())
				results <- result{draw, err, request}
			}(request)
		}
		close(start)
		var success result
		var blocked int
		for range 2 {
			r := <-results
			if r.err == nil {
				require.Nil(t, success.draw)
				success = r
			} else {
				require.ErrorIs(t, r.err, service.ErrLotteryLimitReached)
				blocked++
			}
		}
		require.NotNil(t, success.draw)
		require.Equal(t, 1, blocked)
		require.Zero(t, success.draw.AvailableDraws)
		replayed, err := s.repo.DrawLottery(ctx, userID, "recharge-lottery", success.request, 0, time.Now())
		require.NoError(t, err)
		require.Equal(t, success.draw.DrawID, replayed.DrawID)
		require.Zero(t, replayed.AvailableDraws)
		s.balance(t, userID, 101)
		s.participation(t, userID, "100", 0, 1)
		var ledger, draws int
		require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM activity_lottery_draws WHERE user_id=$1`, userID).Scan(&draws))
		require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM activity_reward_ledger WHERE user_id=$1`, userID).Scan(&ledger))
		require.Equal(t, 1, draws)
		require.Equal(t, 1, ledger)
	})
}
