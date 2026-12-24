//go:build unit

package repository

import (
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestProtectedBalanceBatchTakesWalletLockAndSetsDurabilityInOneRoundTrip(t *testing.T) {
	for _, busy := range []bool{false, true} {
		name := "admitted"
		if busy {
			name = "lock_timeout_before_write"
		}
		t.Run(name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer func() { _ = db.Close() }()
			mock.ExpectBegin()
			lock := mock.ExpectExec(`(?s)WITH settings AS MATERIALIZED.*set_config\('lock_timeout', '20ms', true\).*set_config\('synchronous_commit', 'on', true\).*pg_advisory_xact_lock.*FROM settings`).WithArgs(int64(42))
			if busy {
				lock.WillReturnError(&pq.Error{Code: "55P03"})
				mock.ExpectRollback()
			} else {
				lock.WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectQuery(`WITH RECURSIVE input AS MATERIALIZED`).WillReturnRows(
					sqlmock.NewRows([]string{"position", "granted", "busy", "persisted", "invalid_wallet", "covered_alone"}).AddRow(1, true, false, true, false, true),
				)
				mock.ExpectCommit()
			}
			repo := &userRepository{sql: db}
			got, err := repo.ReserveDurableBalanceBatch(t.Context(), 42, decimal.Zero, []service.DurableBalanceBatchItem{holdBatchItem("0.10")})
			if busy {
				require.ErrorIs(t, err, service.ErrDurableBalanceWalletLockBusy)
				require.Nil(t, got)
			} else {
				require.NoError(t, err)
				require.Equal(t, []service.DurableBalanceBatchDecision{service.DurableBalanceBatchAdmitted}, got)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
