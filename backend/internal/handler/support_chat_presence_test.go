package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type chatPresenceFixture struct {
	online bool
	err    error
	writes int
	actor  int64
	lease  uuid.UUID
	action service.SupportChatPresenceAction
}

func (f *chatPresenceFixture) Online(context.Context) (bool, error) {
	return f.online, f.err
}

func (f *chatPresenceFixture) Update(_ context.Context, actor int64, lease uuid.UUID, action service.SupportChatPresenceAction) (bool, error) {
	f.writes++
	f.actor, f.lease, f.action = actor, lease, action
	return action != service.SupportChatPresenceStop, f.err
}

func TestSupportChatAvailabilityIsPublicAndDoesNotCreateSession(t *testing.T) {
	store := &chatPresenceFixture{online: true}
	h := NewSupportChatHandler(service.NewSupportChatService(nil, store))
	router := gin.New()
	router.GET("/api/v1/support-chat/availability", SupportChatPrivateRequest, h.GetAvailability)
	request := func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/support-chat/availability", nil))
		return w
	}
	for _, status := range []string{"online", "offline"} {
		store.online = status == "online"
		w := request()
		require.Equal(t, http.StatusOK, w.Code)
		require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
		require.Empty(t, w.Result().Cookies())
		var body struct{ Data map[string]any }
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		require.Equal(t, map[string]any{"availability": status}, body.Data)
	}
	store.err = errors.New("fixture store unavailable")
	w := request()
	require.Equal(t, http.StatusServiceUnavailable, w.Code)
	require.NotContains(t, w.Body.String(), store.err.Error())
}

func TestSupportChatPresenceUpdatesRequireSignedInStaff(t *testing.T) {
	store := &chatPresenceFixture{}
	h := NewSupportChatHandler(service.NewSupportChatService(nil, store))
	router := gin.New()
	router.POST("/api/v1/admin/support-chat/availability", SupportChatPrivateRequest, func(c *gin.Context) {
		if role := c.GetHeader("X-Fixture-Role"); role != "" {
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 17})
			c.Set(string(middleware.ContextKeyUserRole), role)
		}
		c.Next()
	}, h.SetAvailability)
	lease := uuid.New()
	for _, test := range []struct {
		role, key, action, lease string
		want                     int
	}{
		{"", "", "start", lease.String(), http.StatusUnauthorized},
		{"user", "", "start", lease.String(), http.StatusForbidden},
		{service.RoleAdmin, "fixture-key", "start", lease.String(), http.StatusForbidden},
		{service.RoleAdmin, "", "unknown", lease.String(), http.StatusBadRequest},
		{service.RoleAdmin, "", "start", uuid.Nil.String(), http.StatusBadRequest},
		{service.RoleAdmin, "", "start", lease.String(), http.StatusOK},
	} {
		body, err := json.Marshal(map[string]string{"lease_id": test.lease, "action": test.action})
		require.NoError(t, err)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/support-chat/availability", strings.NewReader(string(body)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Fixture-Role", test.role)
		if test.key != "" {
			req.Header.Set("X-API-Key", test.key)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, test.want, w.Code, w.Body.String())
	}
	require.Equal(t, 1, store.writes)
	require.EqualValues(t, 17, store.actor)
	require.Equal(t, lease, store.lease)
	require.Equal(t, service.SupportChatPresenceStart, store.action)
}
