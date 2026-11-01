package admin

import (
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

func (h *OfficialPricingHandler) State(c *gin.Context) {
	if h == nil || h.settings == nil {
		response.Error(c, 503, "feature settings unavailable")
		return
	}
	enabled, err := h.settings.OfficialPricingMVPEnabled(c.Request.Context())
	if err != nil {
		response.Error(c, 503, "feature settings unavailable")
		return
	}
	response.Success(c, gin.H{"enabled": enabled, "advanced_enabled": false})
}
func (h *OfficialPricingHandler) SetState(c *gin.Context) {
	if h == nil || h.settings == nil {
		response.Error(c, 503, "feature settings unavailable")
		return
	}
	var input struct {
		Enabled *bool `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&input); err != nil || input.Enabled == nil {
		response.BadRequest(c, "enabled boolean required")
		return
	}
	if err := h.settings.SetOfficialPricingMVPEnabled(c.Request.Context(), *input.Enabled); err != nil {
		response.Error(c, 503, "failed to save official pricing switch")
		return
	}
	c.Header("Cache-Control", "no-store")
	response.Success(c, gin.H{"enabled": *input.Enabled, "advanced_enabled": false})
}

// RequireEnabled enforces the stored switch on every monitoring request.
// Missing settings or DB failure fails closed, not open.
func (h *OfficialPricingHandler) RequireEnabled(c *gin.Context) {
	if h == nil || h.settings == nil {
		c.AbortWithStatus(http.StatusServiceUnavailable)
		return
	}
	enabled, err := h.settings.OfficialPricingMVPEnabled(c.Request.Context())
	if err != nil {
		c.AbortWithStatus(http.StatusServiceUnavailable)
		return
	}
	if !enabled {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	c.Next()
}
