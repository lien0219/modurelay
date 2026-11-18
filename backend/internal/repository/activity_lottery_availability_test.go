package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestActivityLotterySuccessReturnsAllRemainingLimits(t *testing.T) {
	now := time.Date(2026, 3, 8, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name                                            string
		granted, used, perUser, daily, drawnToday, want int
	}{
		{name: "last daily chance", granted: 10, daily: 1, want: 0},
		{name: "remaining daily allowance", granted: 10, used: 2, daily: 3, drawnToday: 1, want: 1},
		{name: "last lifetime chance", granted: 10, used: 2, perUser: 3, daily: 5, drawnToday: 1, want: 0},
		{name: "zero limits are unlimited", granted: 5, used: 1, want: 3},
		{name: "last earned chance", granted: 1, want: 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			t.Cleanup(func() { _ = db.Close() })
			expectActivityEnforcementStart(mock, now, "lottery", service.ActivityTypeRechargeLottery, service.ActivityStatusPublished, true, true)
			expectActivityLotteryConfig(mock, &now, nil, test.perUser, test.daily)
			expectActivityLotteryAccount(mock, test.granted, test.used)
			if test.daily > 0 {
				mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM activity_lottery_draws").
					WithArgs(int64(11), int64(7), time.Date(2026, 3, 8, 5, 0, 0, 0, time.UTC), time.Date(2026, 3, 9, 4, 0, 0, 0, time.UTC)).
					WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(test.drawnToday))
			}
			mock.ExpectQuery("INSERT INTO activity_lottery_draws").
				WithArgs(int64(11), int64(21), int64(42), int64(7), activityEnforcementRequestID, 500_000, "Published empty prize", "0", now).
				WillReturnRows(sqlmock.NewRows([]string{"id", "created_at"}).AddRow(31, now))
			mock.ExpectExec("UPDATE activity_lottery_draw_accounts").WithArgs(int64(7), int64(11)).
				WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectCommit()

			result, err := (&activityRepository{db: db}).DrawLottery(context.Background(), 7, "configured-activity", activityEnforcementRequestID, 500_000, now)
			require.NoError(t, err)
			require.Equal(t, test.want, result.AvailableDraws)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func activityLotteryRecordedDrawRows(createdAt time.Time, granted, used int, configID any, perUser, daily int) *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "prize_id", "prize_name", "reward_amount", "balance_after", "created_at", "activity_id", "granted_draws", "used_draws", "config_id", "per_user_draw_limit", "daily_draw_limit", "daily_limit_timezone"}).
		AddRow(31, 41, "Historical reward", "8.88", "28.88", createdAt, 11, granted, used, configID, perUser, daily, "America/New_York")
}

func TestActivityLotteryReplayUsesCurrentLimitsAndRequestDay(t *testing.T) {
	now := time.Date(2026, 3, 8, 12, 0, 0, 0, time.UTC)
	createdAt := now.AddDate(0, 0, -1)
	tests := []struct {
		name                                            string
		now, dayStart, dayEnd                           time.Time
		granted, used, perUser, daily, drawnToday, want int
		missingConfig                                   bool
	}{
		{name: "last daily chance stays exhausted on duplicate request", now: now, granted: 10, used: 1, daily: 1, drawnToday: 1},
		{name: "current lifetime cap includes previous versions", now: now, granted: 10, used: 3, perUser: 3},
		{name: "zero limits are unlimited", now: now, granted: 10, used: 1, want: 9},
		{name: "replay yesterday uses today rather than historical draw day", now: now, granted: 10, used: 1, daily: 2, want: 2},
		{name: "spring DST current calendar day is 23 hours", now: now, granted: 10, used: 1, daily: 3, drawnToday: 2, want: 1},
		{name: "fall DST current calendar day is 25 hours", now: time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC), dayStart: time.Date(2026, 11, 1, 4, 0, 0, 0, time.UTC), dayEnd: time.Date(2026, 11, 2, 5, 0, 0, 0, time.UTC), granted: 10, used: 1, daily: 2, drawnToday: 1, want: 1},
		{name: "new configuration limits do not reset consumed draws", now: now, granted: 10, used: 2, perUser: 4, daily: 5, drawnToday: 1, want: 2},
		{name: "lowered lifetime limit never returns negative", now: now, granted: 10, used: 3, perUser: 2},
		{name: "missing account returns zero", now: now},
		{name: "missing current configuration preserves historical success", now: now, granted: 10, used: 1, missingConfig: true},
	}
	for _, afterLocks := range []bool{false, true} {
		stage := map[bool]string{false: "before locks", true: "after locks"}[afterLocks]
		for _, test := range tests {
			if afterLocks && test.missingConfig {
				// The locked path validates the current configuration before its second lookup.
				continue
			}
			t.Run(stage+"/"+test.name, func(t *testing.T) {
				db, mock, err := sqlmock.New()
				require.NoError(t, err)
				t.Cleanup(func() { _ = db.Close() })
				dayStart, dayEnd := test.dayStart, test.dayEnd
				if dayStart.IsZero() {
					dayStart = time.Date(2026, 3, 8, 5, 0, 0, 0, time.UTC)
					dayEnd = time.Date(2026, 3, 9, 4, 0, 0, 0, time.UTC)
				}
				var configID any = int64(21)
				if test.missingConfig {
					configID = nil
				}
				for replay := 0; replay < 2; replay++ {
					if afterLocks {
						expectActivityEnforcementStart(mock, test.now, "lottery", service.ActivityTypeRechargeLottery, service.ActivityStatusPublished, true, true)
						expectActivityLotteryConfig(mock, nil, nil, test.perUser, test.daily)
						mock.ExpectQuery("FROM activity_lottery_draw_accounts").WithArgs(int64(7), int64(11)).
							WillReturnRows(sqlmock.NewRows([]string{"granted_draws", "used_draws"}).AddRow(test.granted, test.used))
					} else {
						mock.ExpectBegin()
					}
					mock.ExpectQuery("LEFT JOIN activity_lottery_configs cfg ON cfg.activity_id = activity.id AND cfg.version = activity.current_config_version").
						WithArgs(int64(7), "configured-activity", activityEnforcementRequestID).
						WillReturnRows(activityLotteryRecordedDrawRows(createdAt, test.granted, test.used, configID, test.perUser, test.daily))
					if !test.missingConfig && test.daily > 0 {
						mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM activity_lottery_draws WHERE activity_id = \\$1 AND user_id = \\$2 AND created_at >= \\$3 AND created_at < \\$4$").
							WithArgs(int64(11), int64(7), dayStart, dayEnd).
							WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(test.drawnToday))
					}
					mock.ExpectRollback()
					result, err := (&activityRepository{db: db}).DrawLottery(context.Background(), 7, "configured-activity", activityEnforcementRequestID, 999_999, test.now)
					require.NoError(t, err)
					require.Equal(t, test.want, result.AvailableDraws)
					require.Equal(t, int64(31), result.DrawID)
					require.Equal(t, int64(41), result.PrizeID)
					require.Equal(t, "Historical reward", result.PrizeName)
					require.Equal(t, "8.88", result.RewardAmount)
					require.Equal(t, "28.88", result.BalanceAfter)
					require.Equal(t, createdAt, result.CreatedAt)
				}
				// No replay can write a draw, consume another chance or credit a reward.
				require.NoError(t, mock.ExpectationsWereMet())
			})
		}
	}
}

func TestActivityLotteryReplayDoesNotReturnUnverifiedCount(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	now := time.Date(2026, 3, 8, 12, 0, 0, 0, time.UTC)
	mock.ExpectBegin()
	mock.ExpectQuery("FROM activity_lottery_draws d").WithArgs(int64(7), "configured-activity", activityEnforcementRequestID).
		WillReturnRows(activityLotteryRecordedDrawRows(now.AddDate(0, 0, -1), 10, 1, int64(21), 0, 1))
	countFailure := errors.New("injected daily count failure")
	mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM activity_lottery_draws").
		WithArgs(int64(11), int64(7), time.Date(2026, 3, 8, 5, 0, 0, 0, time.UTC), time.Date(2026, 3, 9, 4, 0, 0, 0, time.UTC)).
		WillReturnError(countFailure)
	mock.ExpectRollback()
	result, err := (&activityRepository{db: db}).DrawLottery(context.Background(), 7, "configured-activity", activityEnforcementRequestID, 0, now)
	require.ErrorIs(t, err, countFailure)
	require.Nil(t, result)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestActivityLotteryParticipationUsesSharedRemainingLimits(t *testing.T) {
	now := time.Date(2026, 3, 8, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name                                            string
		granted, used, perUser, daily, drawnToday, want int
	}{
		{name: "daily limit is the smallest remainder", granted: 10, used: 1, perUser: 5, daily: 2, drawnToday: 1, want: 1},
		{name: "daily limit exhausted", granted: 10, used: 1, daily: 1, drawnToday: 1},
		{name: "lifetime limit exhausted", granted: 10, used: 1, perUser: 1},
		{name: "zero limits are unlimited", granted: 10, used: 1, want: 9},
		{name: "no earned chances", daily: 2},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			t.Cleanup(func() { _ = db.Close() })
			mock.ExpectQuery("FROM activity_lottery_draw_accounts").WithArgs(int64(11), int64(7)).
				WillReturnRows(sqlmock.NewRows([]string{"granted_draws", "used_draws"}).AddRow(test.granted, test.used))
			if test.daily > 0 {
				mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM activity_lottery_draws").
					WithArgs(int64(11), int64(7), time.Date(2026, 3, 8, 5, 0, 0, 0, time.UTC), time.Date(2026, 3, 9, 4, 0, 0, 0, time.UTC)).
					WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(test.drawnToday))
			}
			mock.ExpectQuery("FROM activity_lottery_qualifications q").WithArgs(int64(7), int64(11)).
				WillReturnRows(sqlmock.NewRows([]string{"config_id", "net_amount", "threshold", "draws", "max_per_order"}))
			mock.ExpectQuery("FROM activity_reward_ledger").WithArgs(int64(11), int64(7)).
				WillReturnRows(sqlmock.NewRows([]string{"sum"}).AddRow("0"))
			config := &service.LotteryConfig{ID: 21, Currency: "USD", RechargeThreshold: "50", PerUserDrawLimit: test.perUser, DailyDrawLimit: test.daily, DailyLimitTimezone: "America/New_York"}
			result, err := loadLotteryParticipation(context.Background(), db, 11, 7, config, now)
			require.NoError(t, err)
			require.Equal(t, test.want, result.AvailableDraws)
			require.Equal(t, test.drawnToday, result.DrawnToday)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestLotteryAvailableDrawsClampsEveryConstraint(t *testing.T) {
	tests := []struct {
		name                 string
		granted, used, today int
		config               *service.LotteryConfig
		want                 int
	}{
		{name: "configuration is required", granted: 10},
		{name: "no configured caps", granted: 10, used: 1, today: 50, config: &service.LotteryConfig{}, want: 9},
		{name: "qualification is the smallest remainder", granted: 2, used: 1, config: &service.LotteryConfig{PerUserDrawLimit: 10, DailyDrawLimit: 5}, want: 1},
		{name: "lifetime cap is the smallest remainder", granted: 10, used: 2, today: 1, config: &service.LotteryConfig{PerUserDrawLimit: 4, DailyDrawLimit: 5}, want: 2},
		{name: "daily cap is the smallest remainder", granted: 10, used: 2, today: 1, config: &service.LotteryConfig{PerUserDrawLimit: 8, DailyDrawLimit: 2}, want: 1},
		{name: "qualification below consumed is zero", granted: 1, used: 2, config: &service.LotteryConfig{}},
		{name: "lowered lifetime cap is zero", granted: 10, used: 5, config: &service.LotteryConfig{PerUserDrawLimit: 2}},
		{name: "lowered daily cap is zero", granted: 10, used: 5, today: 3, config: &service.LotteryConfig{DailyDrawLimit: 2}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			require.Equal(t, test.want, lotteryAvailableDraws(test.granted, test.used, test.today, test.config))
		})
	}
}
