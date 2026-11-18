package repository

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

const activityEnforcementRequestID = "request-1234567890"

func activityEnforcementRows(now time.Time, activityType, status string, enabled bool) *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "slug", "activity_type", "title", "description", "status", "enabled", "sort_order", "current_config_version", "created_at", "updated_at"}).
		AddRow(11, "configured-activity", activityType, "Configured activity", "Retained description", status, enabled, 10, 3, now, now)
}

func expectActivityEnforcementStart(mock sqlmock.Sqlmock, now time.Time, source, activityType, status string, enabled, centerEnabled bool) {
	mock.ExpectBegin()
	if source == "lottery" {
		mock.ExpectQuery("FROM activity_lottery_draws d").
			WithArgs(int64(7), "configured-activity", activityEnforcementRequestID).
			WillReturnRows(sqlmock.NewRows([]string{"id", "prize_id", "prize_name", "reward_amount", "balance_after", "available_draws", "created_at"}))
	} else {
		mock.ExpectQuery("FROM activity_benefit_claims c").
			WithArgs(int64(7), "configured-activity", activityEnforcementRequestID).
			WillReturnRows(sqlmock.NewRows([]string{"id", "reward_amount", "balance_after", "remaining_stock", "created_at"}))
	}
	mock.ExpectQuery("SELECT EXISTS").WithArgs(service.SettingKeyActivityCenterEnabled).
		WillReturnRows(sqlmock.NewRows([]string{"enabled"}).AddRow(centerEnabled))
	if centerEnabled {
		mock.ExpectQuery("FROM activities WHERE slug = \\$1 FOR UPDATE").WithArgs("configured-activity").
			WillReturnRows(activityEnforcementRows(now, activityType, status, enabled))
	}
}

func expectActivityLotteryConfig(mock sqlmock.Sqlmock, startsAt, endsAt *time.Time, perUserLimit, dailyLimit int) {
	mock.ExpectQuery("FROM activity_lottery_configs").WithArgs(int64(11), 3).
		WillReturnRows(sqlmock.NewRows([]string{"id", "version", "currency", "recharge_threshold", "draws_per_threshold", "max_chances_per_order", "per_user_draw_limit", "daily_draw_limit", "daily_limit_timezone", "starts_at", "ends_at"}).
			AddRow(21, 3, "USD", "50", 1, 2, perUserLimit, dailyLimit, "America/New_York", startsAt, endsAt))
	mock.ExpectQuery("FROM activity_lottery_prizes").WithArgs(int64(21)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "amount", "probability_ppm", "sort_order"}).
			AddRow(41, "Published reward", "8.88", 500_000, 10).
			AddRow(42, "Published empty prize", "0", 500_000, 20))
}

func expectActivityLotteryAccount(mock sqlmock.Sqlmock, granted, used int) {
	mock.ExpectQuery("FROM activity_lottery_draw_accounts").WithArgs(int64(7), int64(11)).
		WillReturnRows(sqlmock.NewRows([]string{"granted_draws", "used_draws"}).AddRow(granted, used))
	mock.ExpectQuery("FROM activity_lottery_draws d").
		WithArgs(int64(7), "configured-activity", activityEnforcementRequestID).
		WillReturnRows(sqlmock.NewRows([]string{"id", "prize_id", "prize_name", "reward_amount", "balance_after", "available_draws", "created_at"}))
}

func TestActivityLotteryConfigurationRejectsBeforeRewardWrites(t *testing.T) {
	now := time.Date(2026, 3, 8, 12, 0, 0, 0, time.UTC)
	future := now.Add(time.Second)
	tests := []struct {
		name, stage, status, activityType string
		disabled, centerDisabled          bool
		startsAt, endsAt                  *time.Time
		granted, used, perUser, daily     int
		want                              error
	}{
		{name: "center disabled", stage: "center", centerDisabled: true, want: service.ErrActivityCenterDisabled},
		{name: "activity disabled", stage: "activity", disabled: true, want: service.ErrActivityDisabled},
		{name: "draft is not published", stage: "activity", status: service.ActivityStatusDraft, want: service.ErrActivityDisabled},
		{name: "archived is not published", stage: "activity", status: service.ActivityStatusArchived, want: service.ErrActivityDisabled},
		{name: "wrong activity type", stage: "activity", activityType: service.ActivityTypeLimitedBenefit, want: service.ErrActivityDisabled},
		{name: "missing current version", stage: "config", want: service.ErrActivityConfigInvalid},
		{name: "start is inclusive and future is blocked", stage: "window", startsAt: &future, want: service.ErrActivityNotActive},
		{name: "end is exclusive", stage: "window", endsAt: &now, want: service.ErrActivityNotActive},
		{name: "missing qualification account", stage: "account", want: service.ErrLotteryNoChance},
		{name: "all earned draws used", stage: "limit", granted: 2, used: 2, want: service.ErrLotteryNoChance},
		{name: "lifetime limit covers earlier versions", stage: "limit", granted: 10, used: 3, perUser: 3, want: service.ErrLotteryLimitReached},
		{name: "daily limit uses configured DST calendar day", stage: "daily", granted: 10, daily: 1, want: service.ErrLotteryLimitReached},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			t.Cleanup(func() { _ = db.Close() })
			status, activityType := test.status, test.activityType
			if status == "" {
				status = service.ActivityStatusPublished
			}
			if activityType == "" {
				activityType = service.ActivityTypeRechargeLottery
			}
			expectActivityEnforcementStart(mock, now, "lottery", activityType, status, !test.disabled, !test.centerDisabled)
			if test.stage != "center" && test.stage != "activity" {
				if test.stage == "config" {
					mock.ExpectQuery("FROM activity_lottery_configs").WithArgs(int64(11), 3).WillReturnError(sql.ErrNoRows)
				} else {
					expectActivityLotteryConfig(mock, test.startsAt, test.endsAt, test.perUser, test.daily)
					if test.stage == "account" {
						mock.ExpectQuery("FROM activity_lottery_draw_accounts").WithArgs(int64(7), int64(11)).WillReturnError(sql.ErrNoRows)
					} else if test.stage != "window" {
						expectActivityLotteryAccount(mock, test.granted, test.used)
						if test.stage == "daily" {
							// New York's DST transition makes this calendar day 23 hours.
							mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM activity_lottery_draws").
								WithArgs(int64(11), int64(7), time.Date(2026, 3, 8, 5, 0, 0, 0, time.UTC), time.Date(2026, 3, 9, 4, 0, 0, 0, time.UTC)).
								WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
						}
					}
				}
			}
			mock.ExpectRollback()
			result, err := (&activityRepository{db: db}).DrawLottery(context.Background(), 7, "configured-activity", activityEnforcementRequestID, 0, now)
			require.ErrorIs(t, err, test.want)
			require.Nil(t, result)
			// Any attempted draw insert, balance change or ledger write is unexpected.
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func expectActivityBenefitConfig(mock sqlmock.Sqlmock, startsAt, endsAt *time.Time, fixed, minimum, maximum string) {
	mock.ExpectQuery("FROM activity_benefit_configs").WithArgs(int64(11), 3).
		WillReturnRows(sqlmock.NewRows([]string{"id", "version", "currency", "reward_amount", "random_min_amount", "random_max_amount", "total_stock", "per_user_limit", "starts_at", "ends_at"}).
			AddRow(21, 3, "USD", fixed, minimum, maximum, 10, 1, startsAt, endsAt))
}

func expectActivityBenefitCounts(mock sqlmock.Sqlmock, stockUsed int, dailyCount *int) {
	mock.ExpectQuery("FROM activity_benefit_claims c").WithArgs(int64(7), "configured-activity", activityEnforcementRequestID).
		WillReturnRows(sqlmock.NewRows([]string{"id", "reward_amount", "balance_after", "remaining_stock", "created_at"}))
	mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM activity_benefit_claims WHERE config_id").WithArgs(int64(21)).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(stockUsed))
	if dailyCount != nil {
		mock.ExpectQuery("FROM activity_benefit_claims").
			WithArgs(int64(11), int64(7), time.Date(2026, 11, 17, 16, 0, 0, 0, time.UTC), time.Date(2026, 11, 18, 16, 0, 0, 0, time.UTC)).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(*dailyCount))
	}
}

func TestActivityBenefitConfigurationRejectsBeforeRewardWrites(t *testing.T) {
	now := time.Date(2026, 11, 17, 16, 30, 0, 0, time.UTC)
	future := now.Add(time.Second)
	tests := []struct {
		name, stage, status, activityType string
		disabled, centerDisabled          bool
		startsAt, endsAt                  *time.Time
		want                              error
	}{
		{name: "center disabled", stage: "center", centerDisabled: true, want: service.ErrActivityCenterDisabled},
		{name: "activity disabled", stage: "activity", disabled: true, want: service.ErrActivityDisabled},
		{name: "draft is not published", stage: "activity", status: service.ActivityStatusDraft, want: service.ErrActivityDisabled},
		{name: "archived is not published", stage: "activity", status: service.ActivityStatusArchived, want: service.ErrActivityDisabled},
		{name: "wrong activity type", stage: "activity", activityType: service.ActivityTypeRechargeLottery, want: service.ErrActivityDisabled},
		{name: "missing current version", stage: "config", want: service.ErrActivityConfigInvalid},
		{name: "before start", stage: "window", startsAt: &future, want: service.ErrActivityNotActive},
		{name: "at end", stage: "window", endsAt: &now, want: service.ErrActivityNotActive},
		{name: "stock exhausted", stage: "stock", want: service.ErrBenefitExhausted},
		{name: "daily claim across configuration versions", stage: "daily", want: service.ErrBenefitLimitReached},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			t.Cleanup(func() { _ = db.Close() })
			status, activityType := test.status, test.activityType
			if status == "" {
				status = service.ActivityStatusPublished
			}
			if activityType == "" {
				activityType = service.ActivityTypeLimitedBenefit
			}
			expectActivityEnforcementStart(mock, now, "benefit", activityType, status, !test.disabled, !test.centerDisabled)
			if test.stage != "center" && test.stage != "activity" {
				if test.stage == "config" {
					mock.ExpectQuery("FROM activity_benefit_configs").WithArgs(int64(11), 3).WillReturnError(sql.ErrNoRows)
				} else {
					expectActivityBenefitConfig(mock, test.startsAt, test.endsAt, "5", "0", "0")
					if test.stage == "stock" {
						expectActivityBenefitCounts(mock, 10, nil)
					} else if test.stage == "daily" {
						count := 1
						expectActivityBenefitCounts(mock, 9, &count)
					}
				}
			}
			mock.ExpectRollback()
			result, err := (&activityRepository{db: db}).ClaimBenefit(context.Background(), 7, "configured-activity", activityEnforcementRequestID, now)
			require.ErrorIs(t, err, test.want)
			require.Nil(t, result)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestActivityBenefitRewardAndLedgerShareTransaction(t *testing.T) {
	now := time.Date(2026, 11, 17, 16, 30, 0, 0, time.UTC)
	for _, failLedger := range []bool{false, true} {
		t.Run(map[bool]string{false: "commits exact configured random reward", true: "rolls back balance when ledger fails"}[failLedger], func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			t.Cleanup(func() { _ = db.Close() })
			expectActivityEnforcementStart(mock, now, "benefit", service.ActivityTypeLimitedBenefit, service.ActivityStatusPublished, true, true)
			// The published range is inclusive; equal endpoints give an exact award.
			expectActivityBenefitConfig(mock, &now, nil, "0", "1.25", "1.25")
			count := 0
			expectActivityBenefitCounts(mock, 9, &count)
			mock.ExpectQuery("UPDATE users SET balance = balance \\+ \\$2").WithArgs(int64(7), "1.25").
				WillReturnRows(sqlmock.NewRows([]string{"balance"}).AddRow("21.25"))
			mock.ExpectQuery("INSERT INTO activity_benefit_claims").
				WithArgs(int64(11), int64(21), int64(7), activityEnforcementRequestID, "1.25", "21.25", "2026-11-18", now).
				WillReturnRows(sqlmock.NewRows([]string{"id", "created_at"}).AddRow(31, now))
			ledger := mock.ExpectExec("INSERT INTO activity_reward_ledger").
				WithArgs(int64(7), int64(11), service.ActivityTypeLimitedBenefit, "benefit_claim", int64(31), "1.25", "21.25", "USD", "{}")
			ledgerFailure := errors.New("injected reward ledger failure")
			if failLedger {
				ledger.WillReturnError(ledgerFailure)
				mock.ExpectRollback()
			} else {
				ledger.WillReturnResult(sqlmock.NewResult(1, 1))
				mock.ExpectCommit()
			}
			result, err := (&activityRepository{db: db}).ClaimBenefit(context.Background(), 7, "configured-activity", activityEnforcementRequestID, now)
			if failLedger {
				require.ErrorIs(t, err, ledgerFailure)
				require.Nil(t, result)
			} else {
				require.NoError(t, err)
				require.Equal(t, "1.25", result.RewardAmount)
				require.Equal(t, "21.25", result.BalanceAfter)
				require.Zero(t, result.RemainingStock)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestActivityLotteryPublishedRewardAndLedgerShareTransaction(t *testing.T) {
	now := time.Date(2026, 11, 17, 16, 30, 0, 0, time.UTC)
	tests := []struct {
		name        string
		randomValue int
		prizeID     int64
		prizeName   string
		amount      string
		failLedger  bool
	}{
		{name: "first probability slot credits current published prize", randomValue: 0, prizeID: 41, prizeName: "Published reward", amount: "8.88"},
		{name: "last first-prize probability slot", randomValue: 499_999, prizeID: 41, prizeName: "Published reward", amount: "8.88"},
		{name: "second-prize boundary consumes chance without balance write", randomValue: 500_000, prizeID: 42, prizeName: "Published empty prize", amount: "0"},
		{name: "last probability slot consumes chance without balance write", randomValue: 999_999, prizeID: 42, prizeName: "Published empty prize", amount: "0"},
		{name: "ledger failure rolls back reward and consumed chance", randomValue: 0, prizeID: 41, prizeName: "Published reward", amount: "8.88", failLedger: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			t.Cleanup(func() { _ = db.Close() })
			expectActivityEnforcementStart(mock, now, "lottery", service.ActivityTypeRechargeLottery, service.ActivityStatusPublished, true, true)
			expectActivityLotteryConfig(mock, &now, nil, 5, 0)
			expectActivityLotteryAccount(mock, 10, 2)
			mock.ExpectQuery("INSERT INTO activity_lottery_draws").
				WithArgs(int64(11), int64(21), test.prizeID, int64(7), activityEnforcementRequestID, test.randomValue, test.prizeName, test.amount, now).
				WillReturnRows(sqlmock.NewRows([]string{"id", "created_at"}).AddRow(31, now))
			mock.ExpectExec("UPDATE activity_lottery_draw_accounts").WithArgs(int64(7), int64(11)).
				WillReturnResult(sqlmock.NewResult(0, 1))
			ledgerFailure := errors.New("injected lottery reward ledger failure")
			if test.amount != "0" {
				mock.ExpectQuery("UPDATE users SET balance = balance \\+ \\$2").WithArgs(int64(7), "8.88").
					WillReturnRows(sqlmock.NewRows([]string{"balance"}).AddRow("28.88"))
				ledger := mock.ExpectExec("INSERT INTO activity_reward_ledger").
					WithArgs(int64(7), int64(11), service.ActivityTypeRechargeLottery, "lottery_draw", int64(31), "8.88", "28.88", "USD", `{"prize_id":41,"prize_name":"Published reward"}`)
				if test.failLedger {
					ledger.WillReturnError(ledgerFailure)
				} else {
					ledger.WillReturnResult(sqlmock.NewResult(1, 1))
					mock.ExpectExec("UPDATE activity_lottery_draws SET balance_after").WithArgs(int64(31), "28.88").
						WillReturnResult(sqlmock.NewResult(0, 1))
				}
			}
			if test.failLedger {
				mock.ExpectRollback()
			} else {
				mock.ExpectCommit()
			}
			result, err := (&activityRepository{db: db}).DrawLottery(context.Background(), 7, "configured-activity", activityEnforcementRequestID, test.randomValue, now)
			if test.failLedger {
				require.ErrorIs(t, err, ledgerFailure)
				require.Nil(t, result)
			} else {
				require.NoError(t, err)
				require.Equal(t, test.prizeID, result.PrizeID)
				require.Equal(t, test.prizeName, result.PrizeName)
				require.Equal(t, test.amount, result.RewardAmount)
				// Ten earned chances do not bypass the configured five-draw lifetime cap.
				require.Equal(t, 2, result.AvailableDraws)
				if test.amount == "0" {
					require.Empty(t, result.BalanceAfter)
				} else {
					require.Equal(t, "28.88", result.BalanceAfter)
				}
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
