package handler

import (
	"context"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// GetSiteConcurrency is registered only on the JWT-authenticated user router.
// Do not expose configuration, per-group data or snapshot constituents here.
func (h *SettingHandler) GetSiteConcurrency(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()
	snapshot, err := h.settingService.GetSiteConcurrencySnapshot(ctx)
	if err != nil {
		response.Error(c, 503, "Site concurrency unavailable")
		return
	}
	response.Success(c, snapshot)
}
