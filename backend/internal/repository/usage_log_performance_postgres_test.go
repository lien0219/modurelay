//go:build gateway_performance_postgres && !integration

package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"sort"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// This opt-in harness only accepts the explicitly created, disposable local
// database. It never reads the application's database configuration.
func gatewayPerformanceTestDB(t *testing.T) *sql.DB {
	t.Helper()
	raw := os.Getenv("MODURELAY_GATEWAY_PERFORMANCE_TEST_DATABASE_URL")
	u, err := url.Parse(raw)
	if err != nil || u == nil || u.User == nil || u.User.Username() != "gateway_test" || u.Hostname() != "127.0.0.1" || u.Port() != "55484" || (u.Path != "/gateway_performance_test" && u.Path != "/gateway_performance_test_v2") {
		t.Fatal("set MODURELAY_GATEWAY_PERFORMANCE_TEST_DATABASE_URL to the dedicated gateway_performance_test database on loopback port 55484 as gateway_test")
	}
	db, err := sql.Open("postgres", raw)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	require.NoError(t, db.PingContext(context.Background()))
	return db
}

func TestGatewayPerformancePostgresAdditiveMigration(t *testing.T) {
	db := gatewayPerformanceTestDB(t)
	ctx := context.Background()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	schema := "gateway_performance_" + uuid.NewString()[:8]
	_, err = tx.ExecContext(ctx, "CREATE SCHEMA "+schema)
	require.NoError(t, err)
	_, err = tx.ExecContext(ctx, "SET LOCAL search_path = "+schema)
	require.NoError(t, err)
	_, err = tx.ExecContext(ctx, `CREATE TABLE usage_logs (id BIGSERIAL PRIMARY KEY, first_token_ms INTEGER);
		CREATE INDEX existing_first_token_index ON usage_logs(first_token_ms);
		INSERT INTO usage_logs(first_token_ms) VALUES(321)`)
	require.NoError(t, err)
	migration, err := migrations.FS.ReadFile("284_gateway_performance.sql")
	require.NoError(t, err)
	for i := 0; i < 2; i++ {
		_, err = tx.ExecContext(ctx, string(migration))
		require.NoError(t, err, "additive migration application %d", i+1)
	}
	var original, nullFields, indexes int
	require.NoError(t, tx.QueryRowContext(ctx, `SELECT first_token_ms,
		(display_first_token_ms IS NULL)::int + (upstream_internal_ttft_ms IS NULL)::int +
		(first_output_ms IS NULL)::int + (upstream_header_ms IS NULL)::int +
		(ttft_display_source IS NULL)::int + (upstream_ttft_source IS NULL)::int +
		(gateway_duration_ms IS NULL)::int FROM usage_logs`).Scan(&original, &nullFields))
	require.Equal(t, 321, original)
	require.Equal(t, 7, nullFields, "historical rows must remain unmodified")
	require.NoError(t, tx.QueryRowContext(ctx, "SELECT count(*) FROM pg_indexes WHERE schemaname = $1 AND indexname = 'existing_first_token_index'", schema).Scan(&indexes))
	require.Equal(t, 1, indexes)
}

func TestGatewayPerformancePostgresRoundTripsAndQueries(t *testing.T) {
	db := gatewayPerformanceTestDB(t)
	ctx := context.Background()
	require.NoError(t, ApplyMigrations(ctx, db))
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	tx, err := client.Tx(ctx)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	repo := newUsageLogRepositoryWithSQL(tx.Client(), tx)
	var userID, keyID, accountID int64
	require.NoError(t, scanSingleRow(ctx, tx, "INSERT INTO users(email,password_hash) VALUES ($1,'test-hash') RETURNING id", []any{uuid.NewString() + "@gateway.invalid"}, &userID))
	require.NoError(t, scanSingleRow(ctx, tx, "INSERT INTO api_keys(user_id,key,name) VALUES ($1,$2,'gateway-performance-test') RETURNING id", []any{userID, uuid.NewString()}, &keyID))
	require.NoError(t, scanSingleRow(ctx, tx, "INSERT INTO accounts(name,platform,type) VALUES ('gateway-performance-test','anthropic','apikey') RETURNING id", nil, &accountID))

	value := func(v int) *int { return &v }
	fastSource, upstreamSource := "fast_header", "bedrock_invocation_metrics"
	requestModel := "gateway-performance-" + uuid.NewString()
	newLog := func() *service.UsageLog {
		return &service.UsageLog{UserID: userID, APIKeyID: keyID, AccountID: accountID, Model: requestModel, RequestID: uuid.NewString(), FirstTokenMs: value(900), DisplayFirstTokenMs: value(0), UpstreamInternalTTFTMs: value(120), FirstOutputMs: value(800), UpstreamHeaderMs: value(10), DurationMs: value(1000), GatewayDurationMs: value(1200), TTFTDisplaySource: &fastSource, UpstreamTTFTSource: &upstreamSource, CreatedAt: time.Now().UTC()}
	}
	var records []*service.UsageLog
	assertRoundTrip := func(want *service.UsageLog) {
		t.Helper()
		if want.ID == 0 {
			require.NoError(t, scanSingleRow(ctx, tx, "SELECT id FROM usage_logs WHERE request_id=$1 AND api_key_id=$2", []any{want.RequestID, keyID}, &want.ID))
		}
		got, err := repo.GetByID(ctx, want.ID)
		require.NoError(t, err)
		require.Equal(t, want.FirstTokenMs, got.FirstTokenMs)
		require.Equal(t, want.DisplayFirstTokenMs, got.DisplayFirstTokenMs)
		require.Equal(t, want.UpstreamInternalTTFTMs, got.UpstreamInternalTTFTMs)
		require.Equal(t, want.FirstOutputMs, got.FirstOutputMs)
		require.Equal(t, want.UpstreamHeaderMs, got.UpstreamHeaderMs)
		require.Equal(t, want.DurationMs, got.DurationMs)
		require.Equal(t, want.GatewayDurationMs, got.GatewayDurationMs)
		require.Equal(t, want.TTFTDisplaySource, got.TTFTDisplaySource)
		require.Equal(t, want.UpstreamTTFTSource, got.UpstreamTTFTSource)
		records = append(records, want)
	}

	single := newLog()
	inserted, err := repo.Create(ctx, single)
	require.NoError(t, err)
	require.True(t, inserted)
	assertRoundTrip(single)
	legacy := newLog()
	legacy.FirstTokenMs = value(321)
	legacy.DisplayFirstTokenMs, legacy.UpstreamInternalTTFTMs, legacy.FirstOutputMs, legacy.UpstreamHeaderMs = nil, nil, nil, nil
	legacy.GatewayDurationMs = nil
	legacy.TTFTDisplaySource, legacy.UpstreamTTFTSource = nil, nil
	_, err = repo.Create(ctx, legacy)
	require.NoError(t, err)
	assertRoundTrip(legacy)

	noResult := newLog()
	noResult.DisplayFirstTokenMs = value(50)
	noResult.GatewayDurationMs = value(0)
	require.NoError(t, execUsageLogInsertNoResult(ctx, tx, prepareUsageLogInsert(noResult)))
	assertRoundTrip(noResult)
	batchOne, batchTwo := newLog(), newLog()
	batchOne.DisplayFirstTokenMs, batchTwo.DisplayFirstTokenMs = value(50), nil
	batchTwo.FirstTokenMs, batchTwo.FirstOutputMs = nil, nil
	batchTwo.DurationMs, batchTwo.UpstreamHeaderMs, batchTwo.UpstreamInternalTTFTMs = nil, nil, nil
	batchOne.GatewayDurationMs, batchTwo.GatewayDurationMs = nil, nil
	preparedByKey := make(map[string]usageLogInsertPrepared)
	keys := make([]string, 0, 2)
	for _, record := range []*service.UsageLog{batchOne, batchTwo} {
		key := usageLogBatchKey(record.RequestID, record.APIKeyID)
		keys = append(keys, key)
		preparedByKey[key] = prepareUsageLogInsert(record)
	}
	query, args := buildUsageLogBatchInsertQuery(keys, preparedByKey)
	var batchJSON []byte
	require.NoError(t, scanSingleRow(ctx, tx, query, args, &batchJSON))
	var batchResult []map[string]any
	require.NoError(t, json.Unmarshal(batchJSON, &batchResult))
	require.Len(t, batchResult, 2)
	assertRoundTrip(batchOne)
	assertRoundTrip(batchTwo)

	bestOne, bestTwo := newLog(), newLog()
	bestOne.DisplayFirstTokenMs, bestTwo.DisplayFirstTokenMs = value(700), value(1200)
	bestOne.GatewayDurationMs, bestTwo.GatewayDurationMs = value(1100), value(2100)
	query, args = buildUsageLogBestEffortInsertQuery([]usageLogInsertPrepared{prepareUsageLogInsert(bestOne), prepareUsageLogInsert(bestTwo)})
	_, err = tx.ExecContext(ctx, query, args...)
	require.NoError(t, err)
	assertRoundTrip(bestOne)
	assertRoundTrip(bestTwo)

	// The conflict path keeps the first immutable evidence, including zero.
	duplicate := *single
	duplicate.DisplayFirstTokenMs = value(999)
	duplicate.GatewayDurationMs = value(999)
	inserted, err = repo.Create(ctx, &duplicate)
	require.NoError(t, err)
	require.False(t, inserted)
	got, err := repo.GetByID(ctx, single.ID)
	require.NoError(t, err)
	require.Equal(t, 0, *got.DisplayFirstTokenMs)
	require.Equal(t, 1200, *got.GatewayDurationMs)
	require.Equal(t, 1000, *got.DurationMs)

	metricValue := func(record *service.UsageLog, metric string) *int {
		switch metric {
		case "display_first_token_ms":
			if record.DisplayFirstTokenMs != nil {
				return record.DisplayFirstTokenMs
			}
			return record.FirstTokenMs
		case "first_token_ms":
			return record.FirstTokenMs
		case "upstream_internal_ttft_ms":
			return record.UpstreamInternalTTFTMs
		case "first_output_ms":
			return record.FirstOutputMs
		case "upstream_header_ms":
			return record.UpstreamHeaderMs
		case "gateway_duration_ms":
			if record.GatewayDurationMs != nil { return record.GatewayDurationMs }; return record.DurationMs
		default:
			return record.DurationMs
		}
	}
	for _, metric := range []string{"display_first_token_ms", "first_token_ms", "upstream_internal_ttft_ms", "first_output_ms", "upstream_header_ms", "duration_ms", "gateway_duration_ms"} {
		for _, direction := range []string{"asc", "desc"} {
			t.Run(fmt.Sprintf("sort_%s_%s", metric, direction), func(t *testing.T) {
				expected := append([]*service.UsageLog(nil), records...)
				sort.Slice(expected, func(i, j int) bool {
					a, b := metricValue(expected[i], metric), metricValue(expected[j], metric)
					if a == nil && b != nil {
						return false
					}
					if a != nil && b == nil {
						return true
					}
					if a != nil && b != nil && *a != *b {
						if direction == "asc" {
							return *a < *b
						}
						return *a > *b
					}
					if direction == "asc" {
						return expected[i].ID < expected[j].ID
					}
					return expected[i].ID > expected[j].ID
				})
				for _, exact := range []bool{false, true} {
					filters := usagestats.UsageLogFilters{UserID: userID, Model: requestModel, ExactTotal: exact}
					if !exact {
						filters.UserID = 0
						filters.APIKeyID = 0
						filters.AccountID = 0
						filters.RequestID = ""
					}
					// The model limits both pagination paths to these transaction-local fixtures.
					logs, _, err := repo.ListWithFilters(ctx, pagination.PaginationParams{Page: 1, PageSize: 20, SortBy: metric, SortOrder: direction}, filters)
					require.NoError(t, err)
					require.Len(t, logs, len(expected))
					for i := range logs {
						require.Equal(t, expected[i].ID, logs[i].ID)
					}
					logs, _, err = repo.ListWithFilters(ctx, pagination.PaginationParams{Page: 2, PageSize: 2, SortBy: metric, SortOrder: direction}, filters)
					require.NoError(t, err)
					require.Len(t, logs, 2)
					for i := range logs {
						require.Equal(t, expected[i+2].ID, logs[i].ID)
					}
				}
			})
		}
	}
	min, max := 0, 50
	filters := usagestats.UsageLogFilters{UserID: userID, PerformanceMetric: "display_first_token_ms", MinPerformanceMs: &min, MaxPerformanceMs: &max, TTFTDisplaySource: fastSource, ExactTotal: true}
	logs, page, err := repo.ListWithFilters(ctx, pagination.PaginationParams{Page: 1, PageSize: 20}, filters)
	require.NoError(t, err)
	require.Len(t, logs, 3)
	require.EqualValues(t, 3, page.Total)
	stats, err := repo.GetStatsWithFilters(ctx, filters)
	require.NoError(t, err)
	require.EqualValues(t, 3, stats.TotalRequests)
	filters.MinPerformanceMs, filters.MaxPerformanceMs, filters.TTFTDisplaySource = value(321), value(321), ""
	logs, _, err = repo.ListWithFilters(ctx, pagination.PaginationParams{Page: 1, PageSize: 20}, filters)
	require.NoError(t, err)
	require.Len(t, logs, 1)
	require.Equal(t, legacy.ID, logs[0].ID, "display filtering must include legacy first_token_ms")
	filters.PerformanceMetric, filters.MinPerformanceMs, filters.MaxPerformanceMs = "gateway_duration_ms", value(1000), value(1100)
	logs, _, err = repo.ListWithFilters(ctx, pagination.PaginationParams{Page:1, PageSize:20}, filters)
	require.NoError(t, err)
	require.Len(t, logs, 3, "gateway duration bounds must include historical duration_ms fallback")
	filters.PerformanceMetric = "duration_ms"
	logs, _, err = repo.ListWithFilters(ctx, pagination.PaginationParams{Page:1, PageSize:20}, filters)
	require.NoError(t, err)
	require.Len(t, logs, 6, "duration_ms must retain its original value independent of the gateway duration")
}
