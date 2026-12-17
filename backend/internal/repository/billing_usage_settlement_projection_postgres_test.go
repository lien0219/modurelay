package repository

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestDurableUsageSettlementProjectionArraysMatchEveryLegacyColumn(t *testing.T) {
	db := durableUsageTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	text := ` model,"string" with \ slashes and {braces}; literal NULL `
	nullLiteral := "NULL"
	flag := true
	channel, group := int64(19), int64(37)
	latency := 18
	rate, stats := 1.1234567, .000000018
	created := time.Date(2026, 9, 10, 23, 12, 43, 123456000, time.FixedZone("fixture", 5*3600+30*60))
	logs := []usageLogInsertPrepared{
		prepareUsageLogInsert(&service.UsageLog{UserID: 42, APIKeyID: 15, AccountID: 60, RequestID: "projection-a", Model: "fixture-first", RequestedModel: "fixture-original", UpstreamModel: &text, UpstreamModelMismatch: &flag, ChannelID: &channel, GroupID: &group, SessionID: &nullLiteral,
			InputTokens: 37, OutputTokens: 11, CacheCreation30mTokens: 17, TotalCost: .000000191, ActualCost: .12345678, RateMultiplier: 2.45, AccountRateMultiplier: &rate, AccountStatsCost: &stats, ImageSizeBreakdown: map[string]int{`text"and\values`: 2},
			FirstTokenMs: &latency, UserAgent: &text, Stream: true, LongContextBillingApplied: true, CreatedAt: created}),
		prepareUsageLogInsert(&service.UsageLog{UserID: 42, APIKeyID: 16, AccountID: 61, RequestID: "projection-b", Model: "fixture-second", RequestedModel: "", InputTokens: 3, OutputTokens: 7, TotalCost: .02, ActualCost: .01, RateMultiplier: 1, CreatedAt: created.Add(time.Millisecond)}),
	}
	snapshot := func(tx *sql.Tx) string {
		var rows string
		require.NoError(t, tx.QueryRowContext(ctx, `SELECT jsonb_agg(to_jsonb(l) ORDER BY l.request_id)::text FROM usage_logs l`).Scan(&rows))
		return rows
	}
	legacy, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = legacy.Rollback() }()
	query, args := buildUsageLogBestEffortInsertQuery(logs)
	_, err = legacy.ExecContext(ctx, query, args...)
	require.NoError(t, err)
	expected := snapshot(legacy)
	require.NoError(t, legacy.Rollback())

	projection, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = projection.Rollback() }()
	require.NoError(t, insertDurableUsageProjections(ctx, projection, logs))
	require.JSONEq(t, expected, snapshot(projection))
	require.NoError(t, projection.Commit())
}
