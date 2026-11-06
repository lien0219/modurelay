package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type whitelistAdminRepo struct {
	service.GroupWhitelistRepository
	actor    int64
	input    service.GroupWhitelistUpdate
	groupIDs []int64
}

func (r *whitelistAdminRepo) LoadSnapshot(context.Context, int64, string) (*service.GroupWhitelistSnapshot, error) {
	return &service.GroupWhitelistSnapshot{Revision: 1, Groups: map[int64]service.GroupWhitelistPolicy{20: {}}}, nil
}
func (r *whitelistAdminRepo) Get(_ context.Context, id int64) (*service.GroupWhitelistConfig, error) {
	return &service.GroupWhitelistConfig{GroupID: id, Revision: 2, Users: []service.GroupWhitelistUser{{ID: 42, Email: "member@example.com", Status: "active"}}}, nil
}
func (r *whitelistAdminRepo) ResolveEmails(_ context.Context, emails []string) ([]service.GroupWhitelistUser, error) {
	return []service.GroupWhitelistUser{{ID: 42, Email: emails[0], Status: "active"}}, nil
}
func (r *whitelistAdminRepo) Replace(_ context.Context, groupID, actorID int64, input service.GroupWhitelistUpdate) (*service.GroupWhitelistConfig, error) {
	r.actor = actorID
	r.input = input
	return &service.GroupWhitelistConfig{GroupID: groupID, Enabled: input.Enabled, Revision: input.Revision + 1, Users: []service.GroupWhitelistUser{{ID: 42, Email: "member@example.com"}}}, nil
}
func (r *whitelistAdminRepo) Summaries(_ context.Context, ids []int64) ([]service.GroupWhitelistSummary, error) {
	r.groupIDs = ids
	return []service.GroupWhitelistSummary{{GroupID: 20, Enabled: true, MemberCount: 1}}, nil
}

func newWhitelistAdminRouter(role string, restricted bool) (*gin.Engine, *whitelistAdminRepo) {
	gin.SetMode(gin.TestMode)
	repo := &whitelistAdminRepo{}
	h := &GroupHandler{groupWhitelist: service.NewGroupWhitelistService(repo)}
	r := gin.New()
	r.Use(func(c *gin.Context) {
		if role != "" {
			c.Set(string(middleware.ContextKeyUserRole), role)
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 7})
		}
		if restricted {
			c.Request = c.Request.WithContext(adminaccess.WithPrincipal(c.Request.Context(), &adminaccess.Principal{Policy: adminaccess.Policy{GlobalPermissions: []string{"groups.read", "users.read"}}}))
		}
		c.Next()
	})
	r.GET("/groups/user-whitelist-summary", h.GetUserWhitelistSummary)
	r.GET("/groups/:id/user-whitelist", h.GetUserWhitelist)
	r.PUT("/groups/:id/user-whitelist", h.UpdateUserWhitelist)
	r.POST("/groups/:id/user-whitelist/resolve", h.ResolveUserWhitelistEmails)
	return r, repo
}

func whitelistAdminRequest(r *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestGroupWhitelistAdminAuthorization(t *testing.T) {
	for _, tc := range []struct {
		name, role string
		restricted bool
	}{{"anonymous", "", false}, {"ordinary user", "user", false}, {"restricted admin key", "admin", true}} {
		t.Run(tc.name, func(t *testing.T) {
			r, _ := newWhitelistAdminRouter(tc.role, tc.restricted)
			for _, request := range []struct{ method, path, body string }{{"GET", "/groups/20/user-whitelist", ""}, {"PUT", "/groups/20/user-whitelist", `{"revision":0,"whitelist_enabled":false}`}, {"POST", "/groups/20/user-whitelist/resolve", `{"emails":["x@example.com"]}`}, {"GET", "/groups/user-whitelist-summary?group_ids=20", ""}} {
				w := whitelistAdminRequest(r, request.method, request.path, request.body)
				require.Equal(t, 403, w.Code, w.Body.String())
			}
		})
	}
}

func TestGroupWhitelistAdminUsesAuthenticatedActorAndIDMembers(t *testing.T) {
	r, repo := newWhitelistAdminRouter("admin", false)
	w := whitelistAdminRequest(r, "PUT", "/groups/20/user-whitelist", `{"whitelist_enabled":true,"revision":2,"user_ids":[42,42]}`)
	require.Equal(t, 200, w.Code, w.Body.String())
	require.EqualValues(t, 7, repo.actor)
	require.Equal(t, []int64{42}, repo.input.UserIDs)
	var body map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	data, ok := body["data"].(map[string]any)
	require.True(t, ok)
	require.EqualValues(t, 3, data["revision"])
	w = whitelistAdminRequest(r, "POST", "/groups/20/user-whitelist/resolve", `{"emails":[" MEMBER@Example.COM,\nmember@example.com "]}`)
	require.Equal(t, 200, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), "member@example.com")
	w = whitelistAdminRequest(r, "GET", "/groups/user-whitelist-summary?group_ids=20,30,20", "")
	require.Equal(t, 200, w.Code, w.Body.String())
	require.Equal(t, []int64{20, 30}, repo.groupIDs)
	require.NotContains(t, w.Body.String(), "email")
}

func TestGroupWhitelistAdminRejectsUnsafeAndIncompletePayloads(t *testing.T) {
	r, _ := newWhitelistAdminRouter("admin", false)
	for _, body := range []string{`{}`, `{"revision":0}`, `{"whitelist_enabled":false}`, `{"whitelist_enabled":true,"revision":0}`, `{"whitelist_enabled":false,"revision":0,"created_by":99}`, `{"whitelist_enabled":false,"revision":0,"user_id":42}`, `{"whitelist_enabled":false,"revision":0} {}`, `{"whitelist_enabled":false,"revision":0,"user_ids":[-1]}`} {
		w := whitelistAdminRequest(r, http.MethodPut, "/groups/20/user-whitelist", body)
		require.Equal(t, 400, w.Code, body+": "+w.Body.String())
	}
	for _, ids := range []string{"-1", "20,bad", "0"} {
		w := whitelistAdminRequest(r, http.MethodGet, "/groups/user-whitelist-summary?group_ids="+ids, "")
		require.Equal(t, 400, w.Code, w.Body.String())
	}
}
