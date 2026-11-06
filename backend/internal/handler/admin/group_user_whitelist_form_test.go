package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

type whitelistFormAdmin struct {
	service.AdminService
	input map[string]any
	calls int
}

func (s *whitelistFormAdmin) capture(input any) (*service.Group, error) {
	s.calls++
	raw, _ := json.Marshal(input)
	_ = json.Unmarshal(raw, &s.input)
	return &service.Group{ID: 20, Name: "group", Platform: service.PlatformAnthropic}, nil
}
func (s *whitelistFormAdmin) CreateGroup(_ context.Context, input *service.CreateGroupInput) (*service.Group, error) {
	return s.capture(input)
}
func (s *whitelistFormAdmin) UpdateGroup(_ context.Context, _ int64, input *service.UpdateGroupInput) (*service.Group, error) {
	return s.capture(input)
}

func TestGroupWhitelistFormRejectsUnauthorizedWritesBeforeSavingGroup(t *testing.T) {
	for _, role := range []string{"", "user", "admin"} {
		t.Run(role, func(t *testing.T) {
			router, _ := newWhitelistAdminRouter(role, role == "admin")
			admin := &whitelistFormAdmin{}
			h := &GroupHandler{adminService: admin}
			router.POST("/groups", h.Create)
			router.PUT("/groups/:id", h.Update)
			for _, method := range []string{http.MethodPost, http.MethodPut} {
				path := "/groups"
				if method == http.MethodPut {
					path += "/20"
				}
				w := whitelistAdminRequest(router, method, path, `{"name":"group","user_whitelist":{"whitelist_enabled":true,"revision":0,"user_ids":[42]}}`)
				require.Equal(t, http.StatusForbidden, w.Code, w.Body.String())
			}
			require.Zero(t, admin.calls)
		})
	}
}

func TestGroupWhitelistFormForwardsAuthenticatedActorAndPolicy(t *testing.T) {
	router, repo := newWhitelistAdminRouter("admin", false)
	admin := &whitelistFormAdmin{}
	h := &GroupHandler{adminService: admin, groupWhitelist: service.NewGroupWhitelistService(repo)}
	router.POST("/groups", h.Create)
	router.PUT("/groups/:id", h.Update)
	for _, method := range []string{http.MethodPost, http.MethodPut} {
		path := "/groups"
		if method == http.MethodPut {
			path += "/20"
		}
		w := whitelistAdminRequest(router, method, path, `{"name":"group","user_whitelist":{"whitelist_enabled":true,"revision":0,"user_ids":[42]}}`)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		policy, ok := admin.input["UserWhitelist"].(map[string]any)
		require.True(t, ok, "the policy must travel with the group write")
		require.EqualValues(t, 7, policy["ActorID"])
	}
}

func TestGroupWhitelistFormRejectsIncompletePolicyBeforeGroupWrite(t *testing.T) {
	router, repo := newWhitelistAdminRouter("admin", false)
	admin := &whitelistFormAdmin{}
	h := &GroupHandler{adminService: admin, groupWhitelist: service.NewGroupWhitelistService(repo)}
	router.POST("/groups", h.Create)
	for _, policy := range []string{
		`{}`, `{"whitelist_enabled":false}`, `{"revision":0}`,
		`{"whitelist_enabled":true,"revision":0}`,
		`{"whitelist_enabled":false,"revision":2}`,
		`{"whitelist_enabled":false,"revision":0,"actor_id":99}`,
		`{"whitelist_enabled":false,"revision":0,"user_ids":[-1]}`,
	} {
		w := whitelistAdminRequest(router, "POST", "/groups", `{"name":"group","user_whitelist":`+policy+`}`)
		require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
	}
	require.Zero(t, admin.calls)
}

func TestGroupWhitelistCreateEmailPreviewRetainsAdminAuthorization(t *testing.T) {
	for _, role := range []string{"", "user", "admin"} {
		router, _ := newWhitelistAdminRouter(role, false)
		w := whitelistAdminRequest(router, "POST", "/groups/0/user-whitelist/resolve", `{"emails":[" MEMBER@example.com "]}`)
		if role == "admin" {
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			require.Contains(t, w.Body.String(), "member@example.com")
		} else {
			require.Equal(t, http.StatusForbidden, w.Code, w.Body.String())
		}
	}
}
