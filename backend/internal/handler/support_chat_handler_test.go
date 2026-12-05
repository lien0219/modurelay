package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type chatVisitorRepo struct {
	service.SupportChatRepository
	sent   int
	token  []byte
	result service.SupportChatDetail
}

func (r *chatVisitorRepo) GetVisitor(_ context.Context, hash []byte, _ int64, _ int64) (*service.SupportChatDetail, error) {
	if string(hash) != string(r.token) || r.sent == 0 {
		return nil, nil
	}
	return &r.result, nil
}

func (r *chatVisitorRepo) SendVisitor(_ context.Context, hash []byte, id int64, msg service.SupportChatMessageInput) (*service.SupportChatSendResult, error) {
	r.sent++
	r.token = hash
	r.result = service.SupportChatDetail{Conversation: service.SupportChatConversation{ID: 1, Status: "waiting"}, Messages: []service.SupportChatMessage{{ID: 1, Sender: "visitor", Content: msg.Content}}}
	return &service.SupportChatSendResult{Conversation: r.result.Conversation, Message: r.result.Messages[0]}, nil
}

func TestSupportChatGuestSessionAndIsolation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &chatVisitorRepo{}
	h := NewSupportChatHandler(service.NewSupportChatService(repo, nil))
	router := gin.New()
	router.Use(SupportChatPrivateRequest)
	router.GET("/api/v1/support-chat", h.GetVisitor)
	router.POST("/api/v1/support-chat/session", h.StartVisitorSession)
	router.POST("/api/v1/support-chat/messages", h.SendVisitor)
	router.POST("/api/v1/admin/support-chat/:id/messages", h.SendAdmin)
	call := func(method, path, text, site string, cookie *http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "https://site.test"+path, strings.NewReader(text))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Sec-Fetch-Site", site)
		if cookie != nil {
			req.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}
	root := "/api/v1/support-chat"
	msg := `{"conversation_id":0,"client_id":"ff99c2a4-3005-4104-8b20-80356c33d330","content":"  hello  "}`
	require.Equal(t, 200, call("GET", root, "", "same-origin", nil).Code)
	require.Equal(t, 401, call("POST", root+"/messages", msg, "same-origin", nil).Code)
	session := call("POST", root+"/session", `{}`, "same-origin", nil)
	require.Equal(t, 200, session.Code)
	cookies := session.Result().Cookies()
	require.Len(t, cookies, 1)
	cookie := cookies[0]
	require.True(t, cookie.HttpOnly && cookie.Secure)
	require.Equal(t, http.SameSiteStrictMode, cookie.SameSite)
	require.Equal(t, "/", cookie.Path)
	require.True(t, strings.HasPrefix(cookie.Name, "__Host-"))
	require.Equal(t, 403, call("POST", root+"/messages", msg, "same-site", cookie).Code)
	require.Equal(t, 400, call("POST", root+"/messages", strings.Replace(msg, "  hello  ", strings.Repeat("a", 2001), 1), "same-origin", cookie).Code)
	require.Zero(t, repo.sent)
	sent := call("POST", root+"/messages", msg, "same-origin", cookie)
	require.Equal(t, 200, sent.Code)
	require.Contains(t, sent.Body.String(), `"message":{`)
	require.Contains(t, sent.Body.String(), `"content":"hello"`)
	require.NotContains(t, sent.Body.String(), `admin_sender`)
	require.Len(t, repo.token, 32)
	require.NotContains(t, string(repo.token), cookie.Value)
	read := call("GET", root, "", "same-origin", cookie)
	require.Equal(t, "no-store", read.Header().Get("Cache-Control"))
	require.Contains(t, read.Body.String(), `"content":"hello"`)
	var guest map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(call("GET", root, "", "same-origin", nil).Body.Bytes(), &guest))
	require.Equal(t, "null", string(guest["data"]))
	require.Equal(t, 401, call("POST", "/api/v1/admin/support-chat/1/messages", msg, "same-origin", cookie).Code)
}

func (r *chatVisitorRepo) CountAdminUnread(_ context.Context) (int, error) {
	return 100, nil
}

func TestSupportChatUnreadCountAdminOnly(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupportChatHandler(service.NewSupportChatService(&chatVisitorRepo{}, nil))
	router := gin.New()
	router.GET("/api/v1/admin/support-chat/unread-count", SupportChatPrivateRequest, func(c *gin.Context) {
		if role := c.GetHeader("X-Fixture-Role"); role != "" {
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 7})
			c.Set(string(middleware.ContextKeyUserRole), role)
		}
		c.Next()
	}, h.UnreadCountAdmin)
	for _, tc := range []struct {
		role     string
		adminKey string
		status   int
	}{
		{"", "", http.StatusUnauthorized},
		{"user", "", http.StatusForbidden},
		{service.RoleAdmin, "fixture-admin-key", http.StatusForbidden},
		{service.RoleAdmin, "", http.StatusOK},
	} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/support-chat/unread-count", nil)
		req.Header.Set("X-Fixture-Role", tc.role)
		req.Header.Set("X-API-Key", tc.adminKey)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, tc.status, w.Code)
		if tc.status == http.StatusOK {
			require.Contains(t, w.Body.String(), `"count":100`)
			require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
		}
	}
}

func TestSupportChatStaffRejectsOrdinaryUsersAndAdminKeys(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupportChatHandler(service.NewSupportChatService(nil, nil))
	router := gin.New()
	router.GET("/api/v1/admin/support-chat", func(c *gin.Context) {
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 7})
		c.Set(string(middleware.ContextKeyUserRole), c.GetHeader("X-Fixture-Role"))
		c.Next()
	}, h.ListAdmin)
	for _, test := range []struct{ role, key string }{
		{"user", ""}, {service.RoleAdmin, "fixture-admin-key"},
	} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/support-chat", nil)
		req.Header.Set("X-Fixture-Role", test.role)
		req.Header.Set("X-API-Key", test.key)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, http.StatusForbidden, w.Code)
	}
}
