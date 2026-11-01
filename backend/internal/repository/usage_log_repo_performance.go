package repository

import (
	"fmt"

	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
)

func usageLogPerformanceColumn(metric string) (string, bool) {
	if !usagestats.IsValidPerformanceMetric(metric) {
		return "", false
	}
	if metric == "display_first_token_ms" {
		return "COALESCE(display_first_token_ms, first_token_ms)", true
	}
	if metric == "gateway_duration_ms" {
		return "COALESCE(gateway_duration_ms, duration_ms)", true
	}
	return metric, true
}

func appendUsageLogPerformanceWhereConditions(conditions []string, args []any, filters UsageLogFilters) ([]string, []any, error) {
	if err := filters.ValidatePerformance(); err != nil {
		return nil, nil, err
	}
	column, _ := usageLogPerformanceColumn(filters.PerformanceMetric)
	if filters.MinPerformanceMs != nil {
		conditions = append(conditions, fmt.Sprintf("%s >= $%d::bigint", column, len(args)+1))
		args = append(args, *filters.MinPerformanceMs)
	}
	if filters.MaxPerformanceMs != nil {
		conditions = append(conditions, fmt.Sprintf("%s <= $%d::bigint", column, len(args)+1))
		args = append(args, *filters.MaxPerformanceMs)
	}
	if filters.TTFTDisplaySource != "" {
		conditions = append(conditions, fmt.Sprintf("ttft_display_source = $%d", len(args)+1))
		args = append(args, filters.TTFTDisplaySource)
	}
	return conditions, args, nil
}
