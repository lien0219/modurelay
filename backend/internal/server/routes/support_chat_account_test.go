package routes

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

type supportChatJWTUserRepository struct {
	service.UserRepository
	user *service.User
}

func (r supportChatJWTUserRepository) GetByID(_ context.Context, id int64) (*service.User, error) {
	if id == r.user.ID {
		return r.user, nil
	}
	return nil, service.ErrUserNotFound
}

func (supportChatJWTUserRepository) UpdateUserLastActiveAt(context.Context, int64, time.Time) error {
	return nil
}

func (supportChatJWTUserRepository) GetUserAvatar(context.Context, int64) (*service.UserAvatar, error) {
	return nil, nil
}

type supportChatAccountRecorder struct {
	service.SupportChatRepository
	started                                int
	readID, sentUserID, sentConversationID int64
}

func (r *supportChatAccountRecorder) StartAccount(_ context.Context, userID, previousID int64) (*service.SupportChatConversation, error) {
	r.started++
	return &service.SupportChatConversation{ID: 17, Status: service.SupportChatWaiting, AccountUserID: &userID}, nil
}

func (r *supportChatAccountRecorder) GetAccount(_ context.Context, userID, _, _ int64) (*service.SupportChatDetail, error) {
	r.readID = userID
	return nil, nil
}

func (r *supportChatAccountRecorder) SendAccount(_ context.Context, userID, id int64, _ service.SupportChatMessageInput) (*service.SupportChatSendResult, error) {
	r.sentUserID, r.sentConversationID = userID, id
	return &service.SupportChatSendResult{}, nil
}

func TestSupportChatAccountRouteRequiresVerifiedIdentity(t *testing.T) {
	gin.SetMode(gin.TestMode)
	client := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
	t.Cleanup(func() { _ = client.Close() })
	cfg := &config.Config{}
	cfg.JWT.Secret = "test-secret-for-support-chat-route-32-bytes"
	cfg.JWT.AccessTokenExpireMinutes = 60
	user := &service.User{ID: 42, Email: "support-fixture@example.test", Role: service.RoleUser, Status: service.StatusActive}
	users := supportChatJWTUserRepository{user: user}
	auth := service.NewAuthService(nil, users, nil, nil, cfg, nil, nil, nil, nil, nil, nil, nil, nil)
	jwt := middleware.NewJWTAuthMiddleware(auth, service.NewUserService(users, nil, nil, nil), nil, nil)
	repo := &supportChatAccountRecorder{}
	router := gin.New()
	RegisterSupportChatRoutes(router.Group("/api/v1"), handler.NewSupportChatHandler(service.NewSupportChatService(repo, nil)), jwt, nil, client)
	token, err := auth.GenerateToken(t.Context(), user)
	require.NoError(t, err)
	guest := httptest.NewRecorder()
	guestStart := httptest.NewRequest(http.MethodPost, "/api/v1/support-chat/session", strings.NewReader(`{}`))
	guestStart.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(guest, guestStart)
	require.Equal(t, http.StatusOK, guest.Code)
	cookies := guest.Result().Cookies()
	require.Len(t, cookies, 1)

	call := func(method, path, body, bearer string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, "/api/v1/support-chat/account"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(cookies[0])
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		router.ServeHTTP(w, req)
		return w
	}
	const open = `{"conversation_id":0,"user_id":999}`
	const message = `{"conversation_id":17,"client_id":"ff99c2a4-3005-4104-8b20-80356c33d330","content":"account only","user_id":999}`
	for _, bearer := range []string{"", "invalid"} {
		require.Equal(t, http.StatusUnauthorized, call(http.MethodGet, "", "", bearer).Code)
		require.Equal(t, http.StatusUnauthorized, call(http.MethodPost, "/session", open, bearer).Code)
		require.Equal(t, http.StatusUnauthorized, call(http.MethodPost, "/messages", message, bearer).Code)
	}
	require.Zero(t, repo.started)
	require.Zero(t, repo.readID)
	require.Zero(t, repo.sentUserID)
	w := call(http.MethodPost, "/session", open, token)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), `"account_user_id":42`)
	require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	require.Empty(t, w.Result().Cookies())
	require.Equal(t, 1, repo.started)
	require.Equal(t, http.StatusOK, call(http.MethodGet, "?user_id=999", "", token).Code)
	require.Equal(t, http.StatusOK, call(http.MethodPost, "/messages", message, token).Code)
	require.EqualValues(t, 42, repo.readID)
	require.EqualValues(t, 42, repo.sentUserID)
	require.EqualValues(t, 17, repo.sentConversationID)
}
