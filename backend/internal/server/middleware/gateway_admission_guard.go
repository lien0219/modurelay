package middleware

import (
	"errors"
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// GatewayAdmissionGuard runs after API key authentication and before body
// parsing, user/account waits, or forwarding. Keep the slot until c.Next
// actually returns; canceled clients may still be finalizing paid work.
func GatewayAdmissionGuard(gate *service.GatewayAdmission) gin.HandlerFunc {
	if gate == nil {
		return func(c *gin.Context) { c.Next() }
	}
	return func(c *gin.Context) {
		subject, _ := GetAuthSubjectFromContext(c)
		release, err := gate.Acquire(subject.UserID, subject.Concurrency)
		if err != nil {
			status, typ, message := http.StatusTooManyRequests, "rate_limit_error", "Gateway capacity is busy. Retry after a short delay."
			if errors.Is(err, service.ErrGatewayAdmissionTenantBusy) {
				message = "User gateway capacity is busy. Retry after a short delay."
			} else if !errors.Is(err, service.ErrGatewayAdmissionBusy) {
				status, typ, message = http.StatusServiceUnavailable, "api_error", "Gateway admission is temporarily unavailable."
			}
			c.Abort()
			c.Header("Retry-After", "1")
			path := c.Request.URL.Path
			switch {
			case strings.HasPrefix(path, "/v1beta/") || strings.HasPrefix(path, "/antigravity/v1beta/"):
				GoogleErrorWriter(c, status, message)
			case strings.Contains(path, "/messages"):
				c.JSON(status, gin.H{"type": "error", "error": gin.H{"type": typ, "message": message}})
			default:
				c.JSON(status, gin.H{"error": gin.H{"type": typ, "message": message}})
			}
			return
		}
		defer release()
		c.Next()
	}
}
