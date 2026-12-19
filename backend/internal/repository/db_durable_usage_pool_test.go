//go:build unit

package repository

import (
	"database/sql"
	"testing"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/DATA-DOG/go-sqlmock"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/pkg/billingpool"
	"github.com/Wei-Shaw/sub2api/internal/pkg/dbpoolstats"
	"github.com/stretchr/testify/require"
)

func TestDurableUsagePoolSplitsPrimaryBudgetAndDoesNotBorrowAuditPool(t *testing.T) {
	cfg := billingPoolTestConfig()
	cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns = 20, 18
	cfg.Billing.DurableUsageSettlement.Enabled = true
	cfg.Billing.DurableUsageSettlement.PoolMaxOpenConns = 6
	primary, pm, err := sqlmock.New()
	require.NoError(t, err)
	applyPrimaryDBPoolSettings(primary, cfg)
	closeOps, err := initBillingBackgroundPool(primary, cfg)
	require.NoError(t, err)
	closeSettlement, err := initDurableUsagePool(primary, cfg)
	require.NoError(t, err)
	driver := &primaryWithReadReplicaDriver{Driver: entsql.OpenDB(dialect.Postgres, primary), closeBillingPool: closeOps, closeSettlementPool: closeSettlement}
	client := dbent.NewClient(dbent.Driver(driver))
	t.Cleanup(func() { _ = client.Close() })
	repo, err := ProvideUsageBillingBatchRepository(client, primary, cfg)
	require.NoError(t, err)
	billing, ok := repo.(*usageBillingRepository)
	require.True(t, ok, "provider must return the writer-backed usage repository")
	require.Same(t, primary, billing.db)
	require.NotSame(t, primary, billing.durableUsageDB())
	require.NotSame(t, billingpool.PoolFor(primary), billing.durableUsageDB())
	pools := dbpoolstats.Snapshot(primary)
	require.Equal(t, 14, pools["primary"].MaxOpenConnections)
	require.Equal(t, 6, pools["billing_settlement"].MaxOpenConnections)
	require.Equal(t, 20, pools["primary"].MaxOpenConnections+pools["billing_settlement"].MaxOpenConnections)
	pm.ExpectClose()
	require.NoError(t, client.Close())
	require.NotContains(t, dbpoolstats.Snapshot(primary), "billing_settlement")
	_, err = ProvideUsageBillingBatchRepository(client, primary, cfg)
	require.ErrorContains(t, err, "durable usage settlement pool is not registered")
	require.NoError(t, pm.ExpectationsWereMet())
}

func TestDurableUsagePoolRejectsInvalidRegistrationWithoutFallback(t *testing.T) {
	cfg := billingPoolTestConfig()
	cfg.Billing.DurableUsageSettlement.Enabled = true
	primary, mock, err := sqlmock.New()
	require.NoError(t, err)
	mock.ExpectClose()
	defer func() { require.NoError(t, primary.Close()) }()
	t.Cleanup(func() { durableUsagePools.Delete(primary) })
	var typedNil *sql.DB
	for _, invalid := range []any{struct{}{}, typedNil, primary} {
		durableUsagePools.Store(primary, invalid)
		repo, err := ProvideUsageBillingBatchRepository(nil, primary, cfg)
		require.Nil(t, repo)
		require.ErrorContains(t, err, "invalid durable usage settlement pool registration")
	}
}
