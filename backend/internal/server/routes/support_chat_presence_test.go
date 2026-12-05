package routes

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestSupportChatPresenceGuestRouteTracksStaffOnTheSharedStore(t *testing.T) {
	gin.SetMode(gin.TestMode)
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	h := handler.NewSupportChatHandler(service.NewSupportChatService(nil, repository.NewSupportChatPresenceStore(client)))
	router := gin.New()
	v1 := router.Group("/api/v1")
	RegisterSupportChatRoutes(v1, h, nil, nil, client)
	registerAdminSupportChatRoutes(v1.Group("/admin", func(c *gin.Context) {
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 15})
		c.Set(string(middleware.ContextKeyUserRole), service.RoleAdmin)
		c.Next()
	}), h)

	assertGuest := func(want string) {
		t.Helper()
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/support-chat/availability", nil))
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		require.Contains(t, w.Body.String(), `"availability":"`+want+`"`)
		require.Empty(t, w.Result().Cookies())
	}
	lease := uuid.NewString()
	set := func(action string) {
		t.Helper()
		body := `{"lease_id":"` + lease + `","action":"` + action + `"}`
		req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/support-chat/availability", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	}
	assertGuest("offline")
	set("start")
	assertGuest("online")
	set("stop")
	assertGuest("offline")
	set("renew")
	assertGuest("offline")
}
