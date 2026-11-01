package admin

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/gin-gonic/gin"
)

func parseUsagePerformanceFilters(c *gin.Context) (usagestats.UsageLogFilters, error) {
	filters := usagestats.UsageLogFilters{
		PerformanceMetric: strings.TrimSpace(c.Query("performance_metric")),
		TTFTDisplaySource: strings.TrimSpace(c.Query("ttft_display_source")),
	}
	for key, dest := range map[string]**int{"min_performance_ms": &filters.MinPerformanceMs, "max_performance_ms": &filters.MaxPerformanceMs} {
		if raw, present := c.GetQuery(key); present {
			value, err := strconv.Atoi(strings.TrimSpace(raw))
			if err != nil || value < 0 {
				return filters, fmt.Errorf("invalid %s: use a nonnegative integer", key)
			}
			*dest = &value
		}
	}
	return filters, filters.ValidatePerformance()
}
