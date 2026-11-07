package middleware

import (
	"net/http"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// Only invocation entry points are gated. Model discovery, introspection,
// completed task reads, and resource deletion keep their original behavior.
func groupUserWhitelistInvocation(c *gin.Context) bool {
	if c.Request == nil {
		return false
	}
	// Cancelling already submitted work releases existing billing holds and
	// must remain available after invocation permission is revoked.
	if c.FullPath() == "/v1/images/batches/:id/cancel" {
		return false
	}
	switch c.Request.Method {
	case http.MethodPost, http.MethodPut, http.MethodPatch:
		return true
	case http.MethodGet:
		if isResponsesWebSocketRoute(c) {
			return true
		}
		switch c.FullPath() {
		case "/realtime", "/v1/realtime", "/v1/live/:call_id", "/backend-api/codex/:call_id":
			return true
		}
	}
	return false
}

func abortIfGroupUserWhitelistDenied(c *gin.Context, apiKeyService *service.APIKeyService, key *service.APIKey, google bool) bool {
	if !groupUserWhitelistInvocation(c) {
		c.Request = c.Request.WithContext(service.WithGroupWhitelistNonInvocation(c.Request.Context()))
		return false
	}
	err := apiKeyService.CheckGroupUserWhitelist(c.Request.Context(), key)
	if err == nil {
		return false
	}
	service.MarkOpsClientBusinessLimited(c, service.OpsClientBusinessLimitedReasonLocalPolicyDenied)
	MarkIngressRejected(c, IngressRejectGroupNotAllowed)
	if google {
		abortWithGoogleError(c, infraerrors.Code(err), infraerrors.Message(err))
	} else {
		AbortWithError(c, infraerrors.Code(err), infraerrors.Reason(err), infraerrors.Message(err))
	}
	return true
}
