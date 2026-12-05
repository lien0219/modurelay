package admin

import (
	"bytes"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSiteConcurrencySettingsHandlers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := newTestSettingRepo()
	h := &SettingHandler{settingService: service.NewSettingService(repo, &config.Config{})}
	r := gin.New()
	r.GET("/settings", h.GetSiteConcurrencySettings)
	r.PUT("/settings", h.UpdateSiteConcurrencySettings)
	r.POST("/preview", h.PreviewSiteConcurrency)
	valid := `{"enabled":true,"off_peak_min":100,"off_peak_max":300,"peak_min":800,"peak_max":1500,"peak_start":"18:00","peak_end":"02:00","refresh_interval_seconds":5}`
	call := func(method, path, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		return w
	}
	require.Equal(t, 200, call(http.MethodGet, "/settings", "").Code)
	require.Equal(t, 400, call(http.MethodPut, "/settings", `{}`).Code)
	require.Equal(t, 400, call(http.MethodPut, "/settings", `{"enabled":true}`).Code)
	require.Equal(t, 400, call(http.MethodPost, "/preview", `{"config":{}}`).Code)
	require.Equal(t, 400, call(http.MethodPost, "/preview", `{}`).Code)
	require.Equal(t, 200, call(http.MethodPut, "/settings", valid).Code)
	saved := repo.values[service.SettingKeySiteConcurrency]
	require.NotEmpty(t, saved)
	preview := call(http.MethodPost, "/preview", `{"config":`+valid+`}`)
	require.Equal(t, 200, preview.Code)
	require.Contains(t, preview.Body.String(), `"available":false`)
	require.Equal(t, saved, repo.values[service.SettingKeySiteConcurrency])
	require.Equal(t, "private, no-store", preview.Header().Get("Cache-Control"))
}
