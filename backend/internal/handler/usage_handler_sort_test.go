package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUserUsageListSortParams(t *testing.T) {
	repo := &userUsageRepoCapture{}
	router := newUserUsageRequestTypeTestRouter(repo)

	req := httptest.NewRequest(http.MethodGet, "/usage?sort_by=model&sort_order=ASC", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "model", repo.listParams.SortBy)
	require.Equal(t, "ASC", repo.listParams.SortOrder)
}

func TestUserUsageListSortDefaults(t *testing.T) {
	repo := &userUsageRepoCapture{}
	router := newUserUsageRequestTypeTestRouter(repo)

	req := httptest.NewRequest(http.MethodGet, "/usage", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "created_at", repo.listParams.SortBy)
	require.Equal(t, "desc", repo.listParams.SortOrder)
}

func TestUserUsageListKeepsPerformanceInputsAdministratorOnly(t *testing.T) {
	for _, metric := range []string{"display_first_token_ms", "first_token_ms", "upstream_internal_ttft_ms", "first_output_ms", "upstream_header_ms", "duration_ms", "gateway_duration_ms"} {
		repo := &userUsageRepoCapture{}
		router := newUserUsageRequestTypeTestRouter(repo)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/usage?sort_by="+metric+"&performance_metric="+metric+"&min_performance_ms=0&max_performance_ms=900&ttft_display_source=fast_header", nil))
		require.Equal(t, http.StatusOK, rec.Code)
		require.Equal(t, "id", repo.listParams.SortBy)
		require.Empty(t, repo.listFilters.PerformanceMetric)
		require.Nil(t, repo.listFilters.MinPerformanceMs)
		require.Nil(t, repo.listFilters.MaxPerformanceMs)
		require.Empty(t, repo.listFilters.TTFTDisplaySource)
	}
}
