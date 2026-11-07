//go:build unit

package repository

import (
	"context"
	"testing"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/DATA-DOG/go-sqlmock"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/billingpool"
	"github.com/Wei-Shaw/sub2api/internal/pkg/dbpoolstats"
	"github.com/stretchr/testify/require"
)

func billingPoolTestConfig() *config.Config {
	return &config.Config{Timezone: "UTC", Database: config.DatabaseConfig{Host: "localhost", Port: 5432, User: "postgres", DBName: "test", SSLMode: "disable"}}
}

func TestBillingBackgroundPoolUsesIndependentStrictlyBoundedCapacity(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want int
	}{
		{"", 2}, {"1", 1}, {"2", 2}, {" 3 ", 3}, {"4", 4}, {"5", 4},
		{"0", 2}, {"-1", 2}, {"unlimited", 2}, {"99999999999999999999999999", 2},
	} {
		t.Run(tc.raw, func(t *testing.T) {
			t.Setenv("OPS_BILLING_BACKGROUND_MAX_CONNECTIONS", tc.raw)
			primary, _, err := sqlmock.New()
			require.NoError(t, err)
			t.Cleanup(func() { _ = primary.Close() })
			primary.SetMaxOpenConns(1)
			cleanup, err := initBillingBackgroundPool(primary, billingPoolTestConfig())
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, cleanup()) })
			background := billingpool.PoolFor(primary)
			require.NotSame(t, primary, background)
			require.Equal(t, tc.want, background.Stats().MaxOpenConnections)
			require.Equal(t, 1, primary.Stats().MaxOpenConnections)
			require.Equal(t, tc.want, dbpoolstats.Snapshot(primary)["billing_background"].MaxOpenConnections)
		})
	}
}

func TestManagedDriverClosesAndUnregistersBillingBackgroundPool(t *testing.T) {
	t.Setenv("OPS_BILLING_BACKGROUND_MAX_CONNECTIONS", "")
	primary, pm, err := sqlmock.New()
	require.NoError(t, err)
	cleanup, err := initBillingBackgroundPool(primary, billingPoolTestConfig())
	require.NoError(t, err)
	background := billingpool.PoolFor(primary)
	driver := &primaryWithReadReplicaDriver{Driver: entsql.OpenDB(dialect.Postgres, primary), closeBillingPool: cleanup}
	client := dbent.NewClient(dbent.Driver(driver))
	pm.ExpectClose()
	require.NoError(t, client.Close())
	require.NoError(t, client.Close())
	require.Same(t, primary, billingpool.PoolFor(primary))
	require.NotContains(t, dbpoolstats.Snapshot(primary), "billing_background")
	_, err = background.Conn(context.Background())
	require.ErrorContains(t, err, "database is closed")
	require.NoError(t, pm.ExpectationsWereMet())
}
