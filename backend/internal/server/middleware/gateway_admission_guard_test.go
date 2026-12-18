package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type admissionGuardTestStore struct{}

func (admissionGuardTestStore) ClaimGatewayAdmission(context.Context, string, string, config.GatewayAdmissionConfig) error {
	return nil
}
func (admissionGuardTestStore) ReleaseGatewayAdmission(context.Context, string) error { return nil }

func TestGatewayAdmissionGuardDoesNotFreeCanceledWorkUntilHandlerReturns(t *testing.T) {
	g, err := service.NewGatewayAdmission(context.Background(), config.GatewayAdmissionConfig{Enabled: true,
		SiteRegularLimit: 2, InstanceRegularLimit: 2, RegularUserInstanceLimit: 1}, admissionGuardTestStore{}, "test")
	require.NoError(t, err)
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set(string(ContextKeyUser), AuthSubject{UserID: 42}); c.Next() }, GatewayAdmissionGuard(g))
	started, finish, returned := make(chan struct{}), make(chan struct{}), make(chan struct{})
	router.POST("/v1beta/models/*modelAction", func(c *gin.Context) {
		close(started)
		<-finish
		c.Status(http.StatusNoContent)
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/v1beta/models/fixture:generateContent", nil).WithContext(ctx))
		close(returned)
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("handler never entered")
	}
	cancel()
	blocked := httptest.NewRecorder()
	router.ServeHTTP(blocked, httptest.NewRequest(http.MethodPost, "/v1beta/models/fixture:generateContent", nil))
	require.Equal(t, http.StatusTooManyRequests, blocked.Code)
	require.Contains(t, blocked.Body.String(), "RESOURCE_EXHAUSTED")
	close(finish)
	select {
	case <-returned:
	case <-time.After(time.Second):
		t.Fatal("handler never returned")
	}
	require.NoError(t, g.Close(context.Background()))
}

func TestGatewayAdmissionGuardUsesServerEntitlementNotHeadersForBurst(t *testing.T) {
	ctx := t.Context()
	g, err := service.NewGatewayAdmission(ctx, config.GatewayAdmissionConfig{Enabled: true,
		SiteRegularLimit: 5, InstanceRegularLimit: 5, RegularUserInstanceLimit: 1, InstanceBurstLimit: 3, BurstUserInstanceLimit: 3}, admissionGuardTestStore{}, "test")
	require.NoError(t, err)
	defer func() { require.NoError(t, g.Close(ctx)) }()
	for range 3 {
		done, err := g.Acquire(42, 10)
		require.NoError(t, err)
		defer done()
	}
	router := gin.New()
	router.POST("/v1/responses", func(c *gin.Context) {
		subject := AuthSubject{UserID: 43, Concurrency: 10}
		if c.GetHeader("Authorization") == "Bearer ordinary-test" {
			subject = AuthSubject{UserID: 44, Concurrency: 1}
		}
		c.Set(string(ContextKeyUser), subject)
		c.Next()
	}, GatewayAdmissionGuard(g), func(c *gin.Context) { c.Status(http.StatusNoContent) })
	for _, tc := range []struct {
		key, claimed string
		code         int
	}{
		{"Bearer high-test", "1", http.StatusTooManyRequests},
		{"Bearer ordinary-test", "1000", http.StatusNoContent},
	} {
		req := httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
		req.Header.Set("Authorization", tc.key)
		req.Header.Set("X-User-Concurrency", tc.claimed)
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		require.Equal(t, tc.code, res.Code, res.Body.String())
	}
}
