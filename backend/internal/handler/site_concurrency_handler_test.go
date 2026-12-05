package handler

import (
	"context"
	"encoding/json"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"testing"
)

type siteConcurrencyHandlerRepo struct {
	service.SettingRepository
	value string
}

func (r *siteConcurrencyHandlerRepo) GetValue(context.Context, string) (string, error) {
	if r.value == "" {
		return "", service.ErrSettingNotFound
	}
	return r.value, nil
}
func TestSiteConcurrencyUserResponseDoesNotExposeSettings(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &siteConcurrencyHandlerRepo{}
	s := service.NewSettingService(repo, nil)
	h := NewSettingHandler(s, "test")
	router := gin.New()
	router.GET("/site-concurrency", h.GetSiteConcurrency)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/site-concurrency", nil))
	require.Equal(t, 200, w.Code)
	require.Equal(t, "private, no-store", w.Header().Get("Cache-Control"))
	var payload struct {
		Data map[string]any `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &payload))
	require.Equal(t, false, payload.Data["enabled"])
	require.Nil(t, payload.Data["value"])
	for _, key := range []string{"base", "actual", "off_peak_min", "peak_start", "timezone", "config"} {
		require.NotContains(t, payload.Data, key)
	}
}
