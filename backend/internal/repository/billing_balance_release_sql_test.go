//go:build unit

package repository

import (
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

func TestProtectedBalanceReleaseUsesOneWalletRoundTrip(t *testing.T) {
	const hold = "d45ead14-1d55-4cef-9363-55440d7f1410"
	for _, tc := range []struct {
		name   string
		jobs   []usageBillingRequestKey
		sqlErr error
	}{
		{name: "explicit hold"},
		{name: "explicit and deferred", jobs: []usageBillingRequestKey{{requestID: "video-id", apiKeyID: 15}}},
		{name: "failed reply", sqlErr: errors.New("fixture lost the release response")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer func() { _ = db.Close() }()
			mock.ExpectBegin()
			args := mock.ExpectExec(`SELECT modurelay_release_balance_holds\(\$1,\$2::uuid\[\],\$3::text\[\],\$4::bigint\[\]\)`)
			if len(tc.jobs) == 0 {
				args.WithArgs(int64(42), `{"`+hold+`"}`, nil, nil)
			} else {
				args.WithArgs(int64(42), `{"`+hold+`"}`, `{"video-id"}`, `{15}`)
			}
			if tc.sqlErr != nil {
				args.WillReturnError(tc.sqlErr)
			} else {
				args.WillReturnResult(sqlmock.NewResult(0, 1))
			}
			mock.ExpectRollback()
			tx, err := db.BeginTx(t.Context(), nil)
			require.NoError(t, err)
			err = releaseDurableBalanceInTx(t.Context(), tx, 42, []string{hold}, tc.jobs)
			if tc.sqlErr != nil {
				require.ErrorIs(t, err, tc.sqlErr, "never replay a release with an unknown result")
			} else {
				require.NoError(t, err)
			}
			require.NoError(t, tx.Rollback())
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
