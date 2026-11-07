//go:build unit

package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type whitelistAuthRepository struct {
	service.GroupWhitelistRepository
}

func (r *whitelistAuthRepository) LoadSnapshot(context.Context, int64, string) (*service.GroupWhitelistSnapshot, error) {
	return &service.GroupWhitelistSnapshot{Revision: 1, Groups: map[int64]service.GroupWhitelistPolicy{
		20: {Enabled: true, Members: map[int64]struct{}{42: {}}},
		30: {Enabled: false},
	}}, nil
}

func TestGroupWhitelistAPIKeyProtocolsAndReadCompatibility(t *testing.T) {
	gin.SetMode(gin.TestMode)
	whitelist := service.NewGroupWhitelistService(&whitelistAuthRepository{})
	require.NoError(t, whitelist.Refresh(context.Background()))
	for _, tc := range []struct {
		name, method, path string
		google             bool
		user, group        int64
		want               int
	}{
		{"openai post", http.MethodPost, "/v1/chat/completions", false, 99, 20, 403},
		{"anthropic SSE", http.MethodPost, "/v1/messages", false, 99, 20, 403},
		{"root responses alias", http.MethodPost, "/responses", false, 99, 20, 403},
		{"count tokens upstream", http.MethodPost, "/v1/messages/count_tokens", false, 99, 20, 403},
		{"gemini native", http.MethodPost, "/v1beta/models/gemini-test:generateContent", true, 99, 20, 403},
		{"forced provider alias", http.MethodPost, "/antigravity/v1/messages", false, 99, 20, 403},
		{"responses websocket", http.MethodGet, "/v1/responses", false, 99, 20, 403},
		{"grok realtime websocket", http.MethodGet, "/v1/realtime", false, 99, 20, 403},
		{"grok realtime root alias", http.MethodGet, "/realtime", false, 99, 20, 403},
		{"live sideband websocket", http.MethodGet, "/v1/live/:call_id", false, 99, 20, 403},
		{"codex live sideband alias", http.MethodGet, "/backend-api/codex/:call_id", false, 99, 20, 403},
		{"member", http.MethodPost, "/v1/messages", false, 42, 20, 204},
		{"disabled", http.MethodPost, "/v1/messages", false, 99, 30, 204},
		{"model discovery unchanged", http.MethodGet, "/v1/models", false, 99, 20, 204},
		{"gemini discovery unchanged", http.MethodGet, "/v1beta/models", true, 99, 20, 204},
		{"usage unchanged", http.MethodGet, "/v1/usage", false, 99, 20, 204},
		{"billing introspection unchanged", http.MethodGet, "/v1/sub2api/billing", false, 99, 20, 204},
		{"completed task read unchanged", http.MethodGet, "/v1/images/tasks/old", false, 99, 20, 204},
		{"cancel existing batch unchanged", http.MethodPost, "/v1/images/batches/:id/cancel", false, 99, 20, 204},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &config.Config{RunMode: config.RunModeSimple}
			group := &service.Group{ID: tc.group, Platform: service.PlatformComposite, Status: service.StatusActive, Hydrated: true}
			user := &service.User{ID: tc.user, Status: service.StatusActive, Role: service.RoleAdmin}
			key := &service.APIKey{ID: 100, Key: "existing-test-key", Status: service.StatusActive, UserID: user.ID, User: user, GroupID: &group.ID, Group: group}
			repo := &stubApiKeyRepo{getByKey: func(context.Context, string) (*service.APIKey, error) { return key, nil }}
			svc := service.NewAPIKeyService(repo, nil, nil, nil, nil, nil, cfg)
			svc.SetGroupWhitelistService(whitelist)
			r := gin.New()
			if tc.google {
				r.Use(APIKeyAuthGoogle(svc, cfg))
			} else {
				r.Use(gin.HandlerFunc(NewAPIKeyAuthMiddleware(svc, nil, cfg)))
			}
			called := false
			r.Handle(tc.method, tc.path, func(c *gin.Context) { called = true; c.Status(204) })
			request := httptest.NewRequest(tc.method, tc.path+"?user_id=42&group_id=30", strings.NewReader(`{"user_id":42,"group_id":30,"stream":true}`))
			request.Header.Set("Authorization", "Bearer existing-test-key")
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("X-User-ID", "42")
			request.Header.Set("X-Group-ID", "30")
			response := httptest.NewRecorder()
			r.ServeHTTP(response, request)
			require.Equal(t, tc.want, response.Code, response.Body.String())
			require.Equal(t, tc.want == 204, called, "a rejected request cannot reserve resources, call a provider, or bill")
			if tc.want == 403 {
				require.Contains(t, response.Body.String(), "当前账户未获得该分组的使用权限")
				if tc.google {
					require.Contains(t, response.Body.String(), "PERMISSION_DENIED")
				} else {
					require.Contains(t, response.Body.String(), "GROUP_USER_WHITELIST_FORBIDDEN")
				}
			}
		})
	}
}
