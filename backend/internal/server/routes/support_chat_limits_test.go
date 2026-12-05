package routes

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/handler"
	limiting "github.com/Wei-Shaw/sub2api/internal/middleware"
	authmiddleware "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

type chatLimitsRepository struct{ service.SupportChatRepository }

func (chatLimitsRepository) GetVisitor(context.Context, []byte, int64, int64) (*service.SupportChatDetail, error) {
	return nil, nil
}

func TestSupportChatLimitsUseVerifiedAccountAcrossIPs(t *testing.T) {
	gin.SetMode(gin.TestMode)
	client := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
	t.Cleanup(func() { _ = client.Close() })
	router := gin.New()
	router.GET("/chat", func(c *gin.Context) {
		id := int64(42)
		if c.GetHeader("X-Test-Identity") == "second" {
			id = 43
		}
		c.Set(string(authmiddleware.ContextKeyUser), authmiddleware.AuthSubject{UserID: id})
		c.Next()
	}, supportChatIdentityLimit(limiting.NewRateLimiter(client), "read", 2, true), func(c *gin.Context) { c.Status(200) })
	call := func(ip, identity string) int {
		req := httptest.NewRequest("GET", "/chat?user_id=999", nil)
		req.RemoteAddr = ip
		req.Header.Set("X-Test-Identity", identity)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w.Code
	}
	require.Equal(t, 200, call("192.0.2.1:1234", "first"))
	require.Equal(t, 200, call("192.0.2.2:1234", "first"))
	require.Equal(t, 429, call("192.0.2.3:1234", "first"))
	require.Equal(t, 200, call("192.0.2.1:1234", "second"))
}

func TestSupportChatLimitsSeparateVisitorsBehindOneIP(t *testing.T) {
	gin.SetMode(gin.TestMode)
	client := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
	t.Cleanup(func() { _ = client.Close() })
	router := gin.New()
	RegisterSupportChatRoutes(router.Group("/api/v1"), handler.NewSupportChatHandler(service.NewSupportChatService(chatLimitsRepository{}, nil)), nil, nil, client)
	cookies := make([]*http.Cookie, 13)
	for i := range cookies {
		req := httptest.NewRequest("POST", "/api/v1/support-chat/session", strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, 200, w.Code)
		cookies[i] = w.Result().Cookies()[0]
	}
	read := func(cookie *http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", "/api/v1/support-chat", nil)
		req.AddCookie(cookie)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}
	for range 20 {
		for _, cookie := range cookies {
			require.Equal(t, 200, read(cookie).Code)
		}
	}
	for range 220 {
		require.Equal(t, 200, read(cookies[0]).Code)
	}
	blocked := read(cookies[0])
	require.Equal(t, 429, blocked.Code)
	require.NotEmpty(t, blocked.Header().Get("Retry-After"))
	require.Equal(t, 200, read(cookies[1]).Code)
}
