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
