package repository

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestAPIKeyBatchLastUsedPreservesNewerActivityAndDeletedKeysPostgres(t *testing.T) {
	db := monitoringTestDB(t)
	db.SetMaxOpenConns(4)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	_, err := db.ExecContext(ctx, `CREATE TABLE api_keys (
        id BIGINT PRIMARY KEY, last_used_at TIMESTAMPTZ, updated_at TIMESTAMPTZ,
        deleted_at TIMESTAMPTZ, quota_used NUMERIC NOT NULL DEFAULT 17, status TEXT NOT NULL DEFAULT 'active'
    ); INSERT INTO api_keys (id, last_used_at, updated_at, deleted_at) VALUES
        (1, NULL, '2025-01-01 00:10:00Z', NULL),
        (2, '2025-01-01 00:05:00Z', '2025-01-01 00:06:00Z', NULL),
        (3, NULL, '2025-01-01 00:02:00Z', '2025-01-01 00:02:00Z')`)
	require.NoError(t, err)
	clock := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	r := &apiKeyRepository{sql: db}
	// A lightweight FK-style KEY SHARE read must not block activity updates.
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	var id int64
	require.NoError(t, tx.QueryRowContext(ctx, `SELECT id FROM api_keys WHERE id=1 FOR KEY SHARE`).Scan(&id))
	flushCtx, endFlush := context.WithTimeout(ctx, 2*time.Second)
	defer endFlush()
	require.NoError(t, r.BatchUpdateLastUsed(flushCtx, map[int64]time.Time{
		1: clock.Add(3 * time.Minute), 2: clock.Add(4 * time.Minute), 3: clock.Add(4 * time.Minute), 98: clock,
	}))
	endFlush()
	require.NoError(t, tx.Rollback())
	require.NoError(t, r.BatchUpdateLastUsed(ctx, map[int64]time.Time{1: clock.Add(time.Minute), 2: clock.Add(7 * time.Minute)}))
	for i, minutes := range [][2]int{{3, 10}, {7, 7}, {0, 2}} {
		var last sql.NullTime
		var updated time.Time
		var status, quota string
		require.NoError(t, db.QueryRowContext(ctx, `SELECT last_used_at, updated_at, status, quota_used::text FROM api_keys WHERE id=$1`, i+1).Scan(&last, &updated, &status, &quota))
		require.Equal(t, minutes[0] > 0, last.Valid)
		if last.Valid {
			require.True(t, clock.Add(time.Duration(minutes[0])*time.Minute).Equal(last.Time))
		}
		require.True(t, clock.Add(time.Duration(minutes[1])*time.Minute).Equal(updated))
		require.Equal(t, "active", status)
		require.Equal(t, "17", quota)
	}
	var count int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT count(*) FROM api_keys`).Scan(&count))
	require.Equal(t, 3, count)
}
