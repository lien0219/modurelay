package repository

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestDurableUsageIsolationContinuesWithPrimaryPoolFullPostgres(t *testing.T) {
	db := durableUsageTestDB(t)
	event := makeDurableUsageEvent(t, db, "isolated", 42, .2)
	var schema string
	require.NoError(t, db.QueryRow(`SELECT current_schema()`).Scan(&schema))
	dsn, err := monitoringDSNWithSearchPath(os.Getenv("MODURELAY_MONITORING_TEST_DSN"), schema)
	require.NoError(t, err)
	isolated, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	isolated.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = isolated.Close() })

	// Occupy the entire primary business pool on purpose. Enqueue, health,
	// and settlement must all target the dedicated writer against the same DB.
	db.SetMaxOpenConns(1)
	slot, err := db.Conn(context.Background())
	require.NoError(t, err)
	defer func() { _ = slot.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	repo := &usageBillingRepository{db: db, settlementDB: isolated}
	require.NoError(t, repo.EnqueueDurableUsage(ctx, event))
	_, err = repo.OldestPendingDurableUsageSeconds(ctx)
	require.NoError(t, err)
	batch, err := repo.SettleDurableUsageBatch(ctx, 8)
	require.NoError(t, err)
	require.Equal(t, 1, batch.Processed)
	require.NoError(t, slot.Close())
	assertProtectedBalanceState(t, db, "0.8", "0", 0, 1)

	// Closing the dedicated pool must fail; do not flood a live primary pool
	// with a fallback which silently defeats the operational isolation.
	require.NoError(t, isolated.Close())
	_, err = repo.OldestPendingDurableUsageSeconds(ctx)
	require.ErrorContains(t, err, "database is closed")
	_, err = repo.Apply(ctx, &service.UsageBillingCommand{RequestID: "legacy", UserID: 42, APIKeyID: 15, BalanceCost: .1})
	require.NoError(t, err, "the legacy money path retains its original pool")
	assertProtectedBalanceState(t, db, "0.7", "0", 0, 2)
}
