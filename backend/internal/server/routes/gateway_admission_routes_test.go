package routes

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type admissionRouteStore struct{}

func (admissionRouteStore) ClaimGatewayAdmission(context.Context, string, string, config.GatewayAdmissionConfig) error {
	return nil
}
func (admissionRouteStore) ReleaseGatewayAdmission(context.Context, string) error { return nil }

func TestGatewayAdmissionMountsAcrossTextAliasesBeforeBodyParsing(t *testing.T) {
	gin.SetMode(gin.TestMode)
	g, err := service.NewGatewayAdmission(context.Background(), config.GatewayAdmissionConfig{Enabled: true,
		SiteRegularLimit: 4, InstanceRegularLimit: 4, RegularUserInstanceLimit: 2, ReservedUserID: 60, SiteReservedLimit: 1, InstanceReservedLimit: 1}, admissionRouteStore{}, "fixture")
	require.NoError(t, err)
	defer func() { require.NoError(t, g.Close(context.Background())) }()
	done, err := g.Acquire(60, 0)
	require.NoError(t, err)
	defer done()
	cfg := &config.Config{Gateway: config.GatewayConfig{MaxBodySize: 4096, TextMaxBodySize: 1024}}
	router := gin.New()
	RegisterGatewayRoutes(router, &handler.Handlers{Gateway: &handler.GatewayHandler{}, OpenAIGateway: &handler.OpenAIGatewayHandler{}, AsyncImage: handler.NewAsyncImageHandler(nil, nil)},
		middleware.APIKeyAuthMiddleware(func(c *gin.Context) {
			id := int64(60)
			if c.GetHeader("Authorization") == "Bearer regular-test" {
				id = 42
			}
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: id})
			gID := int64(1)
			c.Set(string(middleware.ContextKeyAPIKey), &service.APIKey{ID: 1, User: &service.User{ID: id}, GroupID: &gID, Group: &service.Group{Platform: service.PlatformOpenAI}})
			c.Next()
		}), nil, nil, nil, nil, nil, cfg, g)
	for _, path := range []string{"/v1/responses", "/responses", "/v1/chat/completions", "/chat/completions", "/v1/messages", "/antigravity/v1/messages", "/backend-api/codex/responses"} {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"model":"one","model":"two"}`))
			req.Header.Set("Content-Type", "application/json")
			// An untrusted user header may not make the reserved tenant a normal tenant.
			req.Header.Set("X-User-ID", "42")
			res := httptest.NewRecorder()
			router.ServeHTTP(res, req)
			require.Equal(t, http.StatusTooManyRequests, res.Code, res.Body.String())
			require.Equal(t, "1", res.Header().Get("Retry-After"))
		})
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"one","model":"two"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer regular-test")
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)
	require.Equal(t, http.StatusBadRequest, res.Code, "regular request still runs the downstream body policy: %s", res.Body.String())
}
