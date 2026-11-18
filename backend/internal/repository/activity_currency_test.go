package repository

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestActivityPaymentRejectsNonUSDWithoutOpeningTransaction(t *testing.T) {
	for _, currency := range []string{"CNY", " cny ", "EUR", ""} {
		t.Run("currency="+currency, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			t.Cleanup(func() { _ = db.Close() })
			now := time.Date(2026, 11, 18, 8, 0, 0, 0, time.UTC)
			result, err := (&activityRepository{db: db}).CompleteBalancePayment(context.Background(), service.CompleteActivityPaymentInput{
				OrderID: 101, UserID: 7, RechargeAmount: "100", Currency: currency, LeaseVersion: now.Add(-time.Minute), CompletedAt: now,
			})
			require.ErrorIs(t, err, service.ErrActivityRequestInvalid)
			require.Nil(t, result)
			// No expectation permits a transaction, order update or qualification write.
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestActivityRedeemRejectsNonUSDWithoutQualificationQueries(t *testing.T) {
	for _, currency := range []string{"CNY", " cny ", "EUR", ""} {
		t.Run("currency="+currency, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			t.Cleanup(func() { _ = db.Close() })
			granted, err := (&activityRepository{db: db}).GrantBalanceRedeemQualificationTx(context.Background(), db, service.BalanceRedeemQualificationInput{
				RedeemCodeID: 201, UserID: 7, RechargeAmount: "100", Currency: currency, RedeemedAt: time.Date(2026, 11, 18, 8, 0, 0, 0, time.UTC),
			})
			require.ErrorIs(t, err, service.ErrActivityRequestInvalid)
			require.Zero(t, granted)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
