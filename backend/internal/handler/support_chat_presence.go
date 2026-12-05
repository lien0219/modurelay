package handler

import (
	"errors"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *SupportChatHandler) GetAvailability(c *gin.Context) {
	online, err := h.service.IsSupportOnline(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	status := "offline"
	if online {
		status = "online"
	}
	response.Success(c, gin.H{"availability": status})
}

func (h *SupportChatHandler) SetAvailability(c *gin.Context) {
	adminID, ok := supportChatAdmin(c)
	if !ok {
		return
	}
	var req struct {
		LeaseID string                            `json:"lease_id"`
		Action  service.SupportChatPresenceAction `json:"action"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ErrorFrom(c, service.ErrSupportChatInvalid)
		return
	}
	accepting, err := h.service.UpdateSupportPresence(c.Request.Context(), adminID, req.LeaseID, req.Action)
	if req.Action == service.SupportChatPresenceRenew && !errors.Is(err, service.ErrSupportChatInvalid) {
		// Explicit start and stop are still audited; presence heartbeats are not.
		middleware.SkipAudit(c)
	}
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	result := gin.H{"accepting": accepting}
	if accepting {
		result["lease_ttl_seconds"] = int(service.SupportChatPresenceLeaseTTL.Seconds())
	}
	response.Success(c, result)
}
