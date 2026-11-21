package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestActivityAdminRecordsEmptyPagePreservesTotal(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT COUNT").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(25))
	mock.ExpectQuery("WITH page_events AS").WillReturnRows(sqlmock.NewRows([]string{"record"}))
	mock.ExpectCommit()
	page, err := (&activityRepository{db: db}).ListAdminRecords(context.Background(), service.ActivityAdminRecordFilter{Kind: "lottery", Page: 3, PageSize: 20}, time.Now())
	require.NoError(t, err)
	require.Equal(t, int64(25), page.Total)
	require.NotNil(t, page.Items)
	require.Empty(t, page.Items)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestActivityAdminRecordsRejectsUntrustedSortBeforeDatabaseAccess(t *testing.T) {
	repo := &activityRepository{}
	for _, filter := range []service.ActivityAdminRecordFilter{
		{Kind: "lottery", Page: 1, PageSize: 20, SortBy: "e.id; SELECT pg_sleep(1)"},
		{Kind: "benefit", Page: 1, PageSize: 20, SortBy: "reward_amount", SortOrder: "DESC; DROP TABLE users"},
	} {
		_, err := repo.ListAdminRecords(context.Background(), filter, time.Now())
		require.ErrorIs(t, err, service.ErrActivityRequestInvalid)
	}
}

func TestActivityAdminRecordRechargesDerivesUserFromEventAndPreservesEmptyPageTotal(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT user_id FROM activity_lottery_draws WHERE id").WithArgs(int64(9)).WillReturnRows(sqlmock.NewRows([]string{"user_id"}).AddRow(42))
	mock.ExpectQuery("WITH credited AS").WithArgs(int64(42), "platform").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(3))
	mock.ExpectQuery("WITH credited AS").WithArgs(int64(42), "platform", 2, 4).WillReturnRows(sqlmock.NewRows([]string{"id", "source", "amount", "credited_at", "payment_type", "order_no"}))
	mock.ExpectCommit()
	page, err := (&activityRepository{db: db}).ListAdminRecordRecharges(context.Background(), "lottery", 9, service.ActivityAdminRechargeFilter{Source: "platform", Page: 3, PageSize: 2})
	require.NoError(t, err)
	require.Equal(t, int64(3), page.Total)
	require.NotNil(t, page.Items)
	require.Empty(t, page.Items)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestActivityAdminRecordRechargesMissingEventIsNotFound(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT user_id FROM activity_benefit_claims WHERE id").WithArgs(int64(9)).WillReturnError(sql.ErrNoRows)
	mock.ExpectRollback()
	_, err = (&activityRepository{db: db}).ListAdminRecordRecharges(context.Background(), "benefit", 9, service.ActivityAdminRechargeFilter{Source: "redeem", Page: 1, PageSize: 20})
	require.ErrorIs(t, err, service.ErrActivityNotFound)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestActivityAdminRecordDetailMissingIsNotFound(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT COUNT").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery("WITH page_events AS").WillReturnRows(sqlmock.NewRows([]string{"record"}))
	mock.ExpectCommit()
	_, err = (&activityRepository{db: db}).GetAdminRecord(context.Background(), "benefit", 100, time.Now())
	require.ErrorIs(t, err, service.ErrActivityNotFound)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestActivityAdminRecordScansCurrentLimitsAndNullableBalance(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT COUNT").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery("WITH page_events AS").WillReturnRows(sqlmock.NewRows([]string{"record", "per_user_limit", "daily_limit", "drawn_today", "current_config"}).AddRow(
		`{"id":1,"kind":"lottery","balance_after":null,"lottery_granted_draws":10,"lottery_used_draws":2}`, 5, 2, 2, true))
	mock.ExpectCommit()
	page, err := (&activityRepository{db: db}).ListAdminRecords(context.Background(), service.ActivityAdminRecordFilter{Kind: "lottery", Page: 1, PageSize: 20}, time.Now())
	require.NoError(t, err)
	require.Nil(t, page.Items[0].BalanceAfter)
	require.Equal(t, 0, page.Items[0].LotteryAvailableDraws)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestActivityAdminRecordWithoutCurrentConfigHasNoAvailableDraws(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT COUNT").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery("WITH page_events AS").WillReturnRows(sqlmock.NewRows([]string{"record", "per_user_limit", "daily_limit", "drawn_today", "current_config"}).AddRow(
		`{"id":1,"kind":"lottery","lottery_granted_draws":10,"lottery_used_draws":2}`, 0, 0, 0, false))
	mock.ExpectCommit()
	page, err := (&activityRepository{db: db}).ListAdminRecords(context.Background(), service.ActivityAdminRecordFilter{Kind: "lottery", Page: 1, PageSize: 20}, time.Now())
	require.NoError(t, err)
	require.Equal(t, 10, page.Items[0].LotteryGrantedDraws)
	require.Zero(t, page.Items[0].LotteryAvailableDraws)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestActivityAdminRecordsLocalTimezoneUsesDSTWindow(t *testing.T) {
	location, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)
	previousLocal := time.Local
	time.Local = location
	t.Cleanup(func() { time.Local = previousLocal })

	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	now := time.Date(2026, time.March, 8, 16, 0, 0, 0, time.UTC)
	// New York's spring-forward day is 23 hours, unlike the database's UTC day.
	dayStart := time.Date(2026, time.March, 8, 5, 0, 0, 0, time.UTC)
	dayEnd := time.Date(2026, time.March, 9, 4, 0, 0, 0, time.UTC)
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT COUNT").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery("WITH page_events AS").WithArgs(20, 0, now, dayStart, dayEnd).
		WillReturnRows(sqlmock.NewRows([]string{"record", "per_user_limit", "daily_limit", "drawn_today", "current_config"}).AddRow(
			`{"id":1,"kind":"lottery","lottery_granted_draws":20,"lottery_used_draws":5}`, 0, 5, 2, true))
	mock.ExpectCommit()
	page, err := (&activityRepository{db: db}).ListAdminRecords(context.Background(), service.ActivityAdminRecordFilter{Kind: "lottery", Page: 1, PageSize: 20}, now)
	require.NoError(t, err)
	require.Equal(t, 3, page.Items[0].LotteryAvailableDraws)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestActivityAdminRecordsDerivesBalanceBeforeOnlyFromEventSnapshot(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT COUNT").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(3))
	mock.ExpectQuery("WITH page_events AS").WillReturnRows(sqlmock.NewRows([]string{"record", "per_user_limit", "daily_limit", "drawn_today", "current_config"}).
		AddRow(`{"id":3,"kind":"lottery","reward_amount":"0.12500000","balance_after":"10.00000000","current_balance":"999"}`, 0, 0, 0, false).
		AddRow(`{"id":2,"kind":"lottery","reward_amount":"0","balance_after":"9.87500000","current_balance":"999"}`, 0, 0, 0, false).
		AddRow(`{"id":1,"kind":"lottery","reward_amount":"0","balance_after":null,"current_balance":"999"}`, 0, 0, 0, false))
	mock.ExpectCommit()
	page, err := (&activityRepository{db: db}).ListAdminRecords(context.Background(), service.ActivityAdminRecordFilter{Kind: "lottery", Page: 1, PageSize: 20}, time.Now())
	require.NoError(t, err)
	raw, err := json.Marshal(page.Items)
	require.NoError(t, err)
	var rows []map[string]any
	require.NoError(t, json.Unmarshal(raw, &rows))
	require.Equal(t, "9.875", rows[0]["balance_before"], "reward subtraction must preserve decimal precision")
	require.Equal(t, "9.875", rows[1]["balance_before"], "zero wins with snapshots retain the historical balance")
	require.Nil(t, rows[2]["balance_before"], "legacy null snapshots must not use the current balance")
	require.Equal(t, []any{}, rows[0]["platform_recharge_preview"])
	require.Equal(t, []any{}, rows[0]["redeem_recharge_preview"])
	require.NoError(t, mock.ExpectationsWereMet())
}
