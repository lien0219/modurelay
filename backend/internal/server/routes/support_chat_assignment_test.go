package routes

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type chatAssignmentRouteRepo struct {
	service.SupportChatRepository
	changes int
	actor   int64
	thread  int64
}

func (r *chatAssignmentRouteRepo) ChangeAssignment(_ context.Context, id, actor int64, _ service.SupportChatAssignmentInput) (*service.SupportChatAssignee, error) {
	r.changes++
	r.actor, r.thread = actor, id
	return &service.SupportChatAssignee{ID: actor}, nil
}

func (*chatAssignmentRouteRepo) ListAssignees(_ context.Context, _ int64) ([]service.SupportChatAssignee, error) {
	return []service.SupportChatAssignee{{ID: 16, Username: "Morgan"}}, nil
}

func TestSupportChatAssignmentRoutesRequireSignedInAdmin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &chatAssignmentRouteRepo{}
	h := handler.NewSupportChatHandler(service.NewSupportChatService(repo, nil))
	router := gin.New()
	const prefix = "/api/v1/admin/support-chat"
	registerAdminSupportChatRoutes(router.Group("/api/v1/admin", func(c *gin.Context) {
		if role := c.GetHeader("X-Fixture-Role"); role != "" {
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 15})
			c.Set(string(middleware.ContextKeyUserRole), role)
		}
		c.Next()
	}), h)
	call := func(method, path, body, role, adminKey string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, prefix+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Fixture-Role", role)
		req.Header.Set("X-API-Key", adminKey)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}
	for _, c := range []struct {
		role, key string
		want      int
	}{
		{"", "", http.StatusUnauthorized},
		{"user", "", http.StatusForbidden},
		{service.RoleAdmin, "fixture-api-key", http.StatusForbidden},
	} {
		require.Equal(t, c.want, call(http.MethodGet, "/assignees", "", c.role, c.key).Code)
		require.Equal(t, c.want, call(http.MethodPost, "/17/assignment", `{"action":"claim"}`, c.role, c.key).Code)
	}
	for _, invalid := range []string{`{"action":"invalid"}`, `{"action":"claim","admin_id":16}`, `{"action":"release","admin_id":16}`, `{"action":"transfer"}`, `{"action":"transfer","admin_id":15}`} {
		require.Equal(t, http.StatusBadRequest, call(http.MethodPost, "/17/assignment", invalid, service.RoleAdmin, "").Code)
	}
	require.Zero(t, repo.changes)
	assignees := call(http.MethodGet, "/assignees", "", service.RoleAdmin, "")
	require.Equal(t, http.StatusOK, assignees.Code)
	require.Contains(t, assignees.Body.String(), `"username":"Morgan"`)
	require.Equal(t, "no-store", assignees.Header().Get("Cache-Control"))
	claim := call(http.MethodPost, "/17/assignment", `{"action":"claim"}`, service.RoleAdmin, "")
	require.Equal(t, http.StatusOK, claim.Code, claim.Body.String())
	require.Equal(t, 1, repo.changes)
	require.EqualValues(t, 15, repo.actor)
	require.EqualValues(t, 17, repo.thread)
}
