//go:build unit

package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type whitelistListUsers struct {
	service.UserRepository
	calls int
}

func (r *whitelistListUsers) GetByID(_ context.Context, id int64) (*service.User, error) {
	r.calls++
	return &service.User{ID: id, AllowedGroups: []int64{2}}, nil
}

type whitelistListGroups struct {
	service.GroupRepository
	groups []service.Group
	calls  int
}

func (r *whitelistListGroups) ListActive(context.Context) ([]service.Group, error) {
	r.calls++
	return r.groups, nil
}

type whitelistListSubs struct {
	service.UserSubscriptionRepository
	calls int
}

func (r *whitelistListSubs) ListActiveByUserID(_ context.Context, id int64) ([]service.UserSubscription, error) {
	r.calls++
	return []service.UserSubscription{{UserID: id, GroupID: 4, Status: service.SubscriptionStatusActive, ExpiresAt: time.Now().Add(time.Hour)}}, nil
}

type whitelistListPolicies struct {
	service.GroupWhitelistRepository
	snapshot *service.GroupWhitelistSnapshot
	loads    int
}

func (r *whitelistListPolicies) LoadSnapshot(context.Context, int64, string) (*service.GroupWhitelistSnapshot, error) {
	r.loads++
	return r.snapshot, nil
}

type whitelistListChannels struct {
	service.ChannelRepository
	channels []service.Channel
}

func (r *whitelistListChannels) ListAll(context.Context) ([]service.Channel, error) {
	return r.channels, nil
}

type whitelistListSettings struct{ service.SettingRepository }

func (whitelistListSettings) GetMultiple(context.Context, []string) (map[string]string, error) {
	return map[string]string{service.SettingKeyModelPlazaEnabled: "true", service.SettingKeyAvailableChannelsEnabled: "true"}, nil
}

func TestGroupWhitelistUserListVisibilityPrivacyAndQueryCount(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, count := range []int{1, 1000} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			groups := &whitelistListGroups{groups: []service.Group{
				{ID: 2, Name: "granted-exclusive", Platform: "openai", IsExclusive: true, SubscriptionType: "standard", RateMultiplier: 0.8},
				{ID: 3, Name: "hidden-exclusive", Platform: "openai", IsExclusive: true, SubscriptionType: "standard"},
				{ID: 4, Name: "active-subscription", Platform: "openai", IsExclusive: true, SubscriptionType: "subscription"},
			}}
			policies := &whitelistListPolicies{snapshot: &service.GroupWhitelistSnapshot{Revision: 1, Groups: map[int64]service.GroupWhitelistPolicy{
				2: {Enabled: true, Members: map[int64]struct{}{99: {}}},
				3: {Enabled: true, Members: map[int64]struct{}{42: {}}},
				4: {Enabled: true, Members: map[int64]struct{}{99: {}}},
			}}}
			ids := []int64{2, 3, 4}
			for i := range count {
				id := int64(i + 10)
				groups.groups = append(groups.groups, service.Group{ID: id, Name: fmt.Sprint("public-", id), Platform: "openai", SubscriptionType: "standard", RateMultiplier: 1.5})
				policies.snapshot.Groups[id] = service.GroupWhitelistPolicy{Enabled: i%2 == 0, Members: map[int64]struct{}{99: {}}}
				ids = append(ids, id)
			}
			users, subs := &whitelistListUsers{}, &whitelistListSubs{}
			whitelist := service.NewGroupWhitelistService(policies)
			keys := service.NewAPIKeyService(nil, users, groups, subs, nil, nil, &config.Config{})
			keys.SetGroupWhitelistService(whitelist)
			channels := &whitelistListChannels{channels: []service.Channel{{ID: 1, Name: "Channel", Status: service.StatusActive, GroupIDs: ids,
				ModelMapping: map[string]map[string]string{"openai": {"test-model": "test-model"}},
			}}}
			settings := service.NewSettingService(whitelistListSettings{}, &config.Config{})
			plaza := NewModelPlazaHandler(service.NewModelPlazaService(channels, groups, nil, nil, nil), keys, settings)
			availableChannels := NewAvailableChannelHandler(service.NewChannelService(channels, groups, nil, nil, nil), keys, settings)
			availableGroups := NewAPIKeyHandler(keys)

			request := func(path string, userID int64, handler gin.HandlerFunc) *httptest.ResponseRecorder {
				w := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(w)
				c.Request = httptest.NewRequest(http.MethodGet, path+"?user_id=99", nil)
				if userID > 0 {
					c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: userID})
				}
				handler(c)
				return w
			}
			for _, endpoint := range []struct {
				path        string
				handler     gin.HandlerFunc
				groupsCalls int
			}{
				{"/api/v1/groups/available", availableGroups.GetAvailableGroups, 1},
				{"/api/v1/model-plaza", plaza.Get, 1},
				{"/api/v1/channels/available", availableChannels.List, 2},
			} {
				t.Run(endpoint.path, func(t *testing.T) {
					for _, userID := range []int64{42, 99, 42} {
						// Model a control-plane refresh outside the measured handler.
						// Race instrumentation can make the whole table exceed the
						// real 2s lease; stale-snapshot denial is tested separately.
						require.NoError(t, whitelist.Refresh(context.Background()))
						loadsBeforeRequest := policies.loads
						groups.calls, users.calls, subs.calls = 0, 0, 0
						w := request(endpoint.path, userID, endpoint.handler)
						require.Equal(t, http.StatusOK, w.Code, w.Body.String())
						var body struct {
							Data json.RawMessage `json:"data"`
						}
						require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
						var rows []map[string]any
						switch endpoint.path {
						case "/api/v1/groups/available":
							require.NoError(t, json.Unmarshal(body.Data, &rows))
						case "/api/v1/model-plaza":
							var data struct {
								Groups []map[string]any `json:"groups"`
							}
							require.NoError(t, json.Unmarshal(body.Data, &data))
							rows = data.Groups
							require.Equal(t, "private, no-store", w.Header().Get("Cache-Control"))
						case "/api/v1/channels/available":
							var data []struct {
								Platforms []struct {
									Groups []map[string]any `json:"groups"`
								} `json:"platforms"`
							}
							require.NoError(t, json.Unmarshal(body.Data, &data))
							require.Len(t, data, 1)
							rows = data[0].Platforms[0].Groups
						}
						require.Len(t, rows, count+2, "whitelist denial must not filter otherwise visible groups")
						for _, row := range rows {
							id := int64(row["id"].(float64))
							require.NotEqual(t, int64(3), id, "membership must never grant exclusive visibility")
							policy := policies.snapshot.Groups[id]
							require.Equal(t, !policy.Enabled || userID == 99, row["user_whitelist_allowed"])
							if endpoint.path == "/api/v1/groups/available" {
								require.Equal(t, policy.Enabled, row["user_whitelist_enabled"], "selector categories must distinguish enabled-and-authorized from disabled policies")
							} else {
								require.NotContains(t, row, "user_whitelist_enabled", "selector metadata must stay scoped to the authenticated group picker")
							}
							for _, private := range []string{"user_ids", "users", "emails", "members", "whitelist_enabled", "member_count"} {
								require.NotContains(t, row, private)
							}
						}
						require.Equal(t, endpoint.groupsCalls, groups.calls)
						require.Equal(t, 1, users.calls)
						require.Equal(t, 1, subs.calls)
						require.Equal(t, loadsBeforeRequest, policies.loads, "list size must not add whitelist SQL/Redis calls")
					}
				})
			}
			loadsBeforeAnonymous := policies.loads
			w := request("/api/v1/model-plaza", 0, plaza.Get)
			require.Equal(t, http.StatusOK, w.Code)
			require.NotContains(t, w.Body.String(), "user_whitelist_allowed", "anonymous responses must omit personalized state")
			require.NotContains(t, w.Body.String(), "user_whitelist_enabled")
			require.NotContains(t, w.Body.String(), "granted-exclusive")
			require.NotContains(t, w.Body.String(), "hidden-exclusive")
			require.Equal(t, loadsBeforeAnonymous, policies.loads)
			require.Equal(t, http.StatusUnauthorized, request("/api/v1/groups/available", 0, availableGroups.GetAvailableGroups).Code)
			require.Equal(t, http.StatusUnauthorized, request("/api/v1/channels/available", 0, availableChannels.List).Code)
		})
	}
}
