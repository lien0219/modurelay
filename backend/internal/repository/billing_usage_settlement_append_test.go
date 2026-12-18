//go:build unit

package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func journalAppendUnitEvent(user int64, request string) service.DurableUsageEvent {
	cost := .18
	cmd := service.UsageBillingCommand{
		UserID: user, APIKeyID: user + 1, AccountID: 3, Model: "unit-model", RequestID: request,
		BalanceCost: cost, ExpectedUsageCost: &cost, BalanceReservationID: uuid.NewString(),
	}
	cmd.Normalize()
	return service.DurableUsageEvent{Version: service.DurableUsageEventVersion, Command: cmd, Usage: service.UsageLog{
		UserID: user, APIKeyID: cmd.APIKeyID, AccountID: cmd.AccountID, RequestID: request, ActualCost: cost, TotalCost: cost, CreatedAt: time.Now(),
	}}
}

func journalAppendBindingRows(events ...service.DurableUsageEvent) *sqlmock.Rows {
	rows := sqlmock.NewRows([]string{"reservation_id", "user_id", "api_key_id", "request_id", "fingerprint"})
	for _, e := range events {
		c := e.Command
		rows.AddRow(c.BalanceReservationID, c.UserID, c.APIKeyID, c.RequestID, c.RequestFingerprint)
	}
	return rows
}

func TestDurableUsageBatchAppendOnlyLooksUpUnconfirmedInsertions(t *testing.T) {
	for _, partial := range []bool{false, true} {
		name := "all returned"
		if partial {
			name = "fresh snapshot for unresolved only"
		}
		t.Run(name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer func() { _ = db.Close() }()
			r := &usageBillingRepository{db: db}
			one := journalAppendUnitEvent(42, "one")
			two := journalAppendUnitEvent(43, "two")
			mock.ExpectBegin()
			mock.ExpectExec("SET LOCAL synchronous_commit = on").WillReturnResult(sqlmock.NewResult(0, 0))
			insert := mock.ExpectQuery("INSERT INTO billing_usage_settlement_jobs.*RETURNING reservation_id,user_id,api_key_id,request_id,fingerprint").WithArgs(
				pq.Array([]string{one.Command.BalanceReservationID, two.Command.BalanceReservationID}),
				pq.Array([]int64{one.Command.UserID, two.Command.UserID}),
				pq.Array([]string{one.Command.RequestID, two.Command.RequestID}),
				pq.Array([]int64{one.Command.APIKeyID, two.Command.APIKeyID}),
				pq.Array([]string{one.Command.RequestFingerprint, two.Command.RequestFingerprint}), sqlmock.AnyArg())
			if partial {
				insert.WillReturnRows(journalAppendBindingRows(one)).RowsWillBeClosed()
				mock.ExpectQuery("SELECT reservation_id,user_id,api_key_id,request_id,fingerprint FROM billing_usage_settlement_jobs").
					WithArgs(pq.Array([]string{two.Command.BalanceReservationID})).WillReturnRows(journalAppendBindingRows(two)).RowsWillBeClosed()
			} else {
				insert.WillReturnRows(journalAppendBindingRows(one, two)).RowsWillBeClosed()
			}
			mock.ExpectCommit()
			outcomes, err := r.EnqueueDurableUsageBatch(context.Background(), []service.DurableUsageEvent{one, two})
			require.NoError(t, err)
			require.Equal(t, []error{nil, nil}, outcomes)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestDurableUsageBatchAppendReturnedBindingsAloneDoNotConfirmCommit(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	r := &usageBillingRepository{db: db}
	e := journalAppendUnitEvent(42, "one")
	commitError := errors.New("unconfirmed append commit")
	mock.ExpectBegin()
	mock.ExpectExec("SET LOCAL synchronous_commit = on").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery("INSERT INTO billing_usage_settlement_jobs.*RETURNING reservation_id").WillReturnRows(journalAppendBindingRows(e)).RowsWillBeClosed()
	mock.ExpectCommit().WillReturnError(commitError)
	outcomes, err := r.EnqueueDurableUsageBatch(context.Background(), []service.DurableUsageEvent{e})
	require.ErrorIs(t, err, commitError)
	require.Nil(t, outcomes)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestDurableUsageBatchAppendNetworkErrorIsRetriableOnlyBeforeCommit(t *testing.T) {
	for _, before := range []bool{true, false} {
		name := "insert"
		if !before {
			name = "commit ACK"
		}
		t.Run(name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer func() { _ = db.Close() }()
			r := &usageBillingRepository{db: db}
			event := journalAppendUnitEvent(42, "transport-boundary")
			mock.ExpectBegin()
			mock.ExpectExec("SET LOCAL synchronous_commit = on").WillReturnResult(sqlmock.NewResult(0, 0))
			insert := mock.ExpectQuery("INSERT INTO billing_usage_settlement_jobs.*RETURNING reservation_id")
			if before {
				insert.WillReturnError(driver.ErrBadConn)
				mock.ExpectRollback()
			} else {
				insert.WillReturnRows(journalAppendBindingRows(event)).RowsWillBeClosed()
				mock.ExpectCommit().WillReturnError(driver.ErrBadConn)
			}
			results, err := r.EnqueueDurableUsageBatch(t.Context(), []service.DurableUsageEvent{event})
			require.Nil(t, results)
			require.ErrorIs(t, err, driver.ErrBadConn)
			if before {
				require.ErrorIs(t, err, service.ErrDurableUsageAppendBeforeCommit)
			} else {
				require.NotErrorIs(t, err, service.ErrDurableUsageAppendBeforeCommit)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
