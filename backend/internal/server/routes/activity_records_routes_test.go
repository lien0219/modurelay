package routes

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestActivityRecordRoutesRequireAdminAuthentication(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	auth := middleware.AdminAuthMiddleware(func(c *gin.Context) {
		if c.GetHeader("Authorization") == "" {
			middleware.AbortWithError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Authorization required")
			return
		}
		middleware.AbortWithError(c, http.StatusForbidden, "FORBIDDEN", "Admin access required")
	})
	audit := middleware.AuditLogMiddleware(func(c *gin.Context) { c.Next() })
	stepUp := middleware.StepUpAuthMiddleware(func(c *gin.Context) { c.Next() })
	handlers := &handler.Handlers{Admin: &handler.AdminHandlers{}, Activity: handler.NewActivityHandler(nil)}
	RegisterAdminRoutes(router.Group("/api/v1"), handlers, auth, audit, stepUp, nil, nil)

	for _, path := range []string{
		"/api/v1/admin/activities/records?kind=lottery",
		"/api/v1/admin/activities/records?kind=benefit",
		"/api/v1/admin/activities/records/lottery/1",
		"/api/v1/admin/activities/records/benefit/1",
		"/api/v1/admin/activities/records/lottery/1/recharges?source=platform",
		"/api/v1/admin/activities/records/benefit/1/recharges?source=redeem",
	} {
		for _, token := range []string{"", "Bearer ordinary-user-token"} {
			t.Run(path+"/"+token, func(t *testing.T) {
				recorder := httptest.NewRecorder()
				request := httptest.NewRequest(http.MethodGet, path, nil)
				request.Header.Set("Authorization", token)
				router.ServeHTTP(recorder, request)
				want := http.StatusForbidden
				if token == "" {
					want = http.StatusUnauthorized
				}
				require.Equal(t, want, recorder.Code, "record reads must inherit the admin authentication boundary")
			})
		}
	}
}
