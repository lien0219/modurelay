//go:build unit

package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type groupWhitelistHandlerRepo struct {
	service.APIKeyRepository
	service.GroupWhitelistRepository
	key *service.APIKey
}

func (r *groupWhitelistHandlerRepo) GetByKey(context.Context, string) (*service.APIKey, error) {
	return r.key, nil
}

func (r *groupWhitelistHandlerRepo) GetByKeyForAuth(context.Context, string) (*service.APIKey, error) {
	return r.key, nil
}

func (r *groupWhitelistHandlerRepo) UpdateLastUsed(context.Context, int64, time.Time) error {
	return nil
}

func (r *groupWhitelistHandlerRepo) LoadSnapshot(context.Context, int64, string) (*service.GroupWhitelistSnapshot, error) {
	return &service.GroupWhitelistSnapshot{Revision: 1, Groups: map[int64]service.GroupWhitelistPolicy{
		24: {Enabled: true, Members: map[int64]struct{}{99: {}}},
	}}, nil
}

func TestGroupWhitelistRealGrokResultLookupAndGenerationResourceBoundary(t *testing.T) {
	h, slots, _, upstream := newGrokMediaSlotHandler(t, false, false)
	groupID := int64(24)
	repo := &groupWhitelistHandlerRepo{key: &service.APIKey{
		ID: 20, Key: "existing-key", UserID: 10, GroupID: &groupID, Status: service.StatusActive,
		User:  &service.User{ID: 10, Status: service.StatusActive, Concurrency: 5},
		Group: &service.Group{ID: groupID, Platform: service.PlatformGrok, Status: service.StatusActive, Hydrated: true, AllowImageGeneration: true},
	}}
	whitelist := service.NewGroupWhitelistService(repo)
	whitelist.Start(context.Background())
	t.Cleanup(whitelist.Stop)
	cfg := &config.Config{RunMode: config.RunModeSimple}
	auth := service.NewAPIKeyService(repo, nil, nil, nil, nil, nil, cfg)
	auth.SetGroupWhitelistService(whitelist)
	billing := service.ProvideBillingCacheService(nil, nil, nil, nil, nil, nil, cfg, nil, whitelist)
	t.Cleanup(billing.Stop)
	h.billingCacheService = billing
	router := gin.New()
	router.Use(gin.HandlerFunc(middleware.NewAPIKeyAuthMiddleware(auth, nil, cfg)))
	router.GET("/v1/videos/:request_id", h.GrokVideoStatus)
	router.POST("/v1/videos/generations", h.GrokVideoGeneration)
	request := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer existing-key")
		req.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		return response
	}
	response := request(http.MethodGet, "/v1/videos/task", "")
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.Equal(t, 1, upstream.calls, "existing owned results retain the original handler and billing path")
	slots.assertReleased(t)
	response = request(http.MethodPost, "/v1/videos/generations", `{"model":"grok-imagine-video","prompt":"test","duration":6}`)
	require.Equal(t, http.StatusForbidden, response.Code, response.Body.String())
	require.Contains(t, response.Body.String(), "GROUP_USER_WHITELIST_FORBIDDEN")
	require.Equal(t, 1, upstream.calls, "denied generation must not reach upstream")
	slots.assertReleased(t)
}
