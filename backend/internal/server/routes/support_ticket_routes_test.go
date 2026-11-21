package routes

import (
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestSupportTicketAttachmentRoutesAreRegisteredInUserAndAdminGroups(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	next := func(c *gin.Context) { c.Next() }
	handlers := &handler.Handlers{
		Admin:          &handler.AdminHandlers{},
		SupportTickets: handler.NewSupportTicketHandler(service.NewSupportTicketService(nil)),
	}
	v1 := router.Group("/api/v1")
	RegisterUserRoutes(v1, handlers, middleware.JWTAuthMiddleware(next), middleware.AuditLogMiddleware(next), nil, nil, &config.Config{})
	RegisterAdminRoutes(v1, handlers, middleware.AdminAuthMiddleware(next), middleware.AuditLogMiddleware(next), middleware.StepUpAuthMiddleware(next), nil, nil)

	registered := map[string]bool{}
	for _, route := range router.Routes() {
		registered[route.Method+" "+route.Path] = true
	}
	require.True(t, registered["GET /api/v1/user/tickets/:id/attachments/:attachmentId"])
	require.True(t, registered["GET /api/v1/admin/tickets/:id/attachments/:attachmentId"])
}
