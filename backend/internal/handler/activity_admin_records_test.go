package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type activityAdminRecordsHandlerRepo struct {
	service.ActivityRepository
	calls  int
	filter service.ActivityAdminRecordFilter
}

func (s *activityAdminRecordsHandlerRepo) ListAdminRecords(_ context.Context, filter service.ActivityAdminRecordFilter, _ time.Time) (*service.ActivityAdminRecordPage, error) {
	s.calls++
	s.filter = filter
	return &service.ActivityAdminRecordPage{Items: []service.ActivityAdminRecord{}, Page: filter.Page, PageSize: filter.PageSize}, nil
}

func (s *activityAdminRecordsHandlerRepo) ListAdminRecordRecharges(_ context.Context, _ string, id int64, filter service.ActivityAdminRechargeFilter) (*service.ActivityAdminRechargePage, error) {
	s.calls++
	if id == 404 {
		return nil, service.ErrActivityNotFound
	}
	return &service.ActivityAdminRechargePage{Items: []service.ActivityAdminRecharge{}, Page: filter.Page, PageSize: filter.PageSize}, nil
}
func (s *activityAdminRecordsHandlerRepo) GetAdminRecord(_ context.Context, _ string, _ int64, _ time.Time) (*service.ActivityAdminRecord, error) {
	s.calls++
	return nil, service.ErrActivityNotFound
}

func TestActivityAdminRecordsRejectsMalformedQuery(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, query := range []string{
		"kind=all", "kind=lottery&page=-1", "kind=lottery&page=oops", "kind=lottery&page_size=101",
		"kind=lottery&page_size=0", "kind=lottery&activity_id=no", "kind=lottery&start_time=2026-01-01",
		"kind=benefit&end_time=oops", "kind=benefit&min_amount=-1", "kind=lottery&min_amount=2&max_amount=1",
		"kind=lottery&recharge_source=external", "kind=lottery&user_status=deleted",
		"kind=benefit&reward_result=negative", "kind=lottery&sort_by=reward_amount%3BDROP+TABLE+users",
		"kind=benefit&sort_order=random", "kind=lottery&min_total_recharged=-1",
		"kind=benefit&min_total_recharged=2&max_total_recharged=1", "kind=lottery&max_total_recharged=1e1000",
	} {
		t.Run(query, func(t *testing.T) {
			repo := &activityAdminRecordsHandlerRepo{}
			h := NewActivityHandler(service.NewActivityService(repo, nil, nil, nil))
			r := gin.New()
			r.GET("/records", h.AdminRecords)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/records?"+query, nil))
			require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
			require.Zero(t, repo.calls)
		})
	}
}

func TestActivityAdminRecordListAndMissingDetail(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &activityAdminRecordsHandlerRepo{}
	h := NewActivityHandler(service.NewActivityService(repo, nil, nil, nil))
	r := gin.New()
	r.GET("/records", h.AdminRecords)
	r.GET("/records/:kind/:id", h.AdminRecordDetail)
	for _, path := range []string{"/records?kind=lottery", "/records?kind=benefit"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		require.Contains(t, w.Body.String(), `"items":[]`)
	}
	for _, path := range []string{"/records/all/1", "/records/benefit/no", "/records/benefit/0"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/records/benefit/12", nil))
	require.Equal(t, http.StatusNotFound, w.Code, w.Body.String())
}

func TestActivityAdminRecordRechargesRejectsInvalidSourceAndMissingRecord(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &activityAdminRecordsHandlerRepo{}
	h := NewActivityHandler(service.NewActivityService(repo, nil, nil, nil))
	r := gin.New()
	r.GET("/records/:kind/:id/recharges", h.AdminRecordRecharges)
	for _, query := range []string{"source=both", "source=platform&page=0", "source=redeem&page_size=101", "source=redeem&page=oops", ""} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/records/lottery/1/recharges?"+query, nil))
		require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
	}
	require.Zero(t, repo.calls)
	for _, tc := range []struct {
		path string
		want int
	}{
		{"/records/lottery/1/recharges?source=platform", http.StatusOK},
		{"/records/benefit/404/recharges?source=redeem", http.StatusNotFound},
		{"/records/all/1/recharges?source=redeem", http.StatusBadRequest},
		{"/records/benefit/no/recharges?source=redeem", http.StatusBadRequest},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
		require.Equal(t, tc.want, w.Code, w.Body.String())
	}
}

func TestActivityAdminRecordsPassesUsefulFiltersToService(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &activityAdminRecordsHandlerRepo{}
	h := NewActivityHandler(service.NewActivityService(repo, nil, nil, nil))
	r := gin.New()
	r.GET("/records", h.AdminRecords)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/records?kind=lottery&recharge_source=both&user_status=disabled&reward_result=won&min_total_recharged=0.00000001&max_total_recharged=100&sort_by=balance_before&sort_order=asc", nil))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Equal(t, "both", repo.filter.RechargeSource)
	require.Equal(t, "disabled", repo.filter.UserStatus)
	require.Equal(t, "won", repo.filter.RewardResult)
	require.Equal(t, "0.00000001", repo.filter.MinTotalRecharged)
	require.Equal(t, "100", repo.filter.MaxTotalRecharged)
	require.Equal(t, "balance_before", repo.filter.SortBy)
	require.Equal(t, "asc", repo.filter.SortOrder)
}
