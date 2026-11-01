//go:build unit

package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestPrepareUsageLogInsert_PreservesIndependentPerformanceValues(t *testing.T) {
	original, display, internal, output, header := 900, 0, 120, 800, 10
	duration, gatewayDuration := 1000, 1200
	source, upstreamSource := "fast_header", "bedrock_invocation_metrics"
	log := &service.UsageLog{
		FirstTokenMs: &original, DisplayFirstTokenMs: &display,
		UpstreamInternalTTFTMs: &internal, FirstOutputMs: &output, UpstreamHeaderMs: &header,
		TTFTDisplaySource: &source, UpstreamTTFTSource: &upstreamSource,
		DurationMs: &duration, GatewayDurationMs: &gatewayDuration,
	}
	prepared := prepareUsageLogInsert(log)
	columns := strings.Split(strings.TrimPrefix(usageLogSelectColumns, "id, "), ", ")
	require.Len(t, prepared.args, len(columns))
	for name, expected := range map[string]int{"first_token_ms": original, "display_first_token_ms": display, "upstream_internal_ttft_ms": internal, "first_output_ms": output, "upstream_header_ms": header, "duration_ms": duration, "gateway_duration_ms": gatewayDuration} {
		index := slicesIndex(columns, name)
		require.GreaterOrEqual(t, index, 0, name)
		require.Equal(t, sql.NullInt64{Int64: int64(expected), Valid: true}, prepared.args[index], name)
	}
	for name, expected := range map[string]string{"ttft_display_source": source, "upstream_ttft_source": upstreamSource} {
		index := slicesIndex(columns, name)
		require.GreaterOrEqual(t, index, 0, name)
		require.Equal(t, sql.NullString{String: expected, Valid: true}, prepared.args[index], name)
	}

	missing := prepareUsageLogInsert(&service.UsageLog{})
	for _, name := range []string{"display_first_token_ms", "upstream_internal_ttft_ms", "first_output_ms", "upstream_header_ms", "gateway_duration_ms", "ttft_display_source", "upstream_ttft_source"} {
		index := slicesIndex(columns, name)
		value, err := missing.args[index].(interface{ Value() (driver.Value, error) }).Value()
		require.NoError(t, err)
		require.Nil(t, value, name)
	}
}

func slicesIndex(values []string, target string) int {
	for i, value := range values {
		if value == target {
			return i
		}
	}
	return -1
}

func TestUsageLogOrderBy_PerformanceNullsLastAndStable(t *testing.T) {
	for _, metric := range []string{"display_first_token_ms", "first_token_ms", "upstream_internal_ttft_ms", "first_output_ms", "upstream_header_ms", "duration_ms", "gateway_duration_ms"} {
		column := metric
		if metric == "display_first_token_ms" {
			column = "COALESCE(display_first_token_ms, first_token_ms)"
		}
		if metric == "gateway_duration_ms" {
			column = "COALESCE(gateway_duration_ms, duration_ms)"
		}
		for _, order := range []string{"asc", "desc"} {
			wantOrder := strings.ToUpper(order)
			require.Equal(t, column+" "+wantOrder+" NULLS LAST, id "+wantOrder, usageLogOrderBy(pagination.PaginationParams{SortBy: metric, SortOrder: order}))
		}
	}
	require.Equal(t, "id DESC", usageLogOrderBy(pagination.PaginationParams{SortBy: "first_token_ms; DROP TABLE usage_logs"}))
}

func TestUsageLogPerformanceFiltersRejectUnsafeInputBeforeSQL(t *testing.T) {
	negative, low, high := -1, 1, 2
	for _, filters := range []usagestats.UsageLogFilters{
		{PerformanceMetric: "duration_ms) OR TRUE"},
		{TTFTDisplaySource: "fast_header' OR TRUE"},
		{MinPerformanceMs: &low}, {MaxPerformanceMs: &high},
		{PerformanceMetric: "duration_ms", MinPerformanceMs: &negative},
		{PerformanceMetric: "duration_ms", MaxPerformanceMs: &negative},
		{PerformanceMetric: "duration_ms", MinPerformanceMs: &high, MaxPerformanceMs: &low},
	} {
		repo := &usageLogRepository{}
		_, _, err := repo.ListWithFilters(context.Background(), pagination.PaginationParams{}, filters)
		require.Error(t, err)
		_, err = repo.GetStatsWithFilters(context.Background(), filters)
		require.Error(t, err)
	}
}
