package billingpool

import (
	"database/sql"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

func TestRegistrationClosesOnlyBackgroundPoolAndRestoresPrimaryFallback(t *testing.T) {
	primary, pm, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = primary.Close() })
	background, bm, err := sqlmock.New()
	require.NoError(t, err)

	require.Same(t, primary, PoolFor(primary))
	cleanup, err := Register(primary, background)
	require.NoError(t, err)
	require.Same(t, background, PoolFor(primary))
	_, err = Register(primary, background)
	require.ErrorContains(t, err, "already registered")
	bm.ExpectClose()
	require.NoError(t, cleanup())
	require.NoError(t, cleanup())
	require.Same(t, primary, PoolFor(primary))
	require.NoError(t, pm.ExpectationsWereMet())
	require.NoError(t, bm.ExpectationsWereMet())
}

func TestRegistrationRejectsPrimaryReuseAndMissingPools(t *testing.T) {
	primary, _, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = primary.Close() })
	for _, pair := range [][2]*sql.DB{{primary, primary}, {nil, primary}, {primary, nil}} {
		_, err := Register(pair[0], pair[1])
		require.Error(t, err)
	}
	require.Nil(t, PoolFor(nil))
}
