package admin

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/stretchr/testify/require"
)

func TestAdminUsageRejectsInvalidPerformanceFilters(t *testing.T) {
	for _, path := range []string{"/admin/usage", "/admin/usage/stats"} {
		for _, query := range []string{
			"performance_metric=unknown", "performance_metric=first_token_ms%3BDROP",
			"min_performance_ms=1", "max_performance_ms=1", "performance_metric=duration_ms&min_performance_ms=-1",
			"performance_metric=duration_ms&max_performance_ms=invalid", "performance_metric=duration_ms&max_performance_ms=9999999999999999999999",
			"performance_metric=duration_ms&min_performance_ms=",
			"performance_metric=duration_ms&min_performance_ms=20&max_performance_ms=10", "ttft_display_source=untrusted",
		} {
			t.Run(path+"?"+query, func(t *testing.T) {
				router := newAdminUsageRequestTypeTestRouter(&adminUsageRepoCapture{})
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path+"?"+query, nil))
				require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
			})
		}
	}
}

func TestAdminUsagePerformanceFiltersPassThrough(t *testing.T) {
	for _, metric := range []string{"display_first_token_ms", "first_token_ms", "upstream_internal_ttft_ms", "first_output_ms", "upstream_header_ms", "duration_ms", "gateway_duration_ms"} {
		for _, path := range []string{"/admin/usage", "/admin/usage/stats"} {
			repo := &adminUsageRepoCapture{}
			router := newAdminUsageRequestTypeTestRouter(repo)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path+"?nocache=true&performance_metric="+metric+"&min_performance_ms=0&max_performance_ms=900&ttft_display_source=original_fallback&sort_by="+metric+"&sort_order=asc", nil))
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			filters := repo.listFilters
			if path == "/admin/usage/stats" {
				filters = repo.statsFilters
			} else {
				require.Equal(t, metric, repo.listParams.SortBy)
			}
			require.Equal(t, metric, filters.PerformanceMetric)
			require.NotNil(t, filters.MinPerformanceMs)
			require.NotNil(t, filters.MaxPerformanceMs)
			require.Equal(t, 0, *filters.MinPerformanceMs)
			require.Equal(t, 900, *filters.MaxPerformanceMs)
			require.Equal(t, "original_fallback", filters.TTFTDisplaySource)
		}
	}
}

func TestUsagePerformanceStatsCacheKeyIsDistinct(t *testing.T) {
	zero, high := 0, 900
	base := usagestats.UsageLogFilters{}
	for _, changed := range []usagestats.UsageLogFilters{
		{PerformanceMetric: "first_token_ms"}, {PerformanceMetric: "display_first_token_ms"},
		{MinPerformanceMs: &zero}, {MaxPerformanceMs: &high}, {TTFTDisplaySource: "fast_header"},
	} {
		require.NotEqual(t, usageStatsCacheKey(base), usageStatsCacheKey(changed))
	}
}

func TestAdminUsageCurrentAndHistoricalFastSourcesPassThrough(t *testing.T) {
	for _, source := range []string{"fast_first_byte", "fast_header"} {
		for _, path := range []string{"/admin/usage", "/admin/usage/stats"} {
			repo := &adminUsageRepoCapture{}
			router := newAdminUsageRequestTypeTestRouter(repo)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path+"?nocache=true&ttft_display_source="+source, nil))
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			filters := repo.listFilters
			if path == "/admin/usage/stats" {
				filters = repo.statsFilters
			}
			require.Equal(t, source, filters.TTFTDisplaySource)
		}
	}
}
