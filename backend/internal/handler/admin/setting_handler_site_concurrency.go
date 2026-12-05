package admin

import (
	"context"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type siteConcurrencyConfigRequest struct {
	Enabled                *bool  `json:"enabled" binding:"required"`
	OffPeakMin             *int64 `json:"off_peak_min" binding:"required"`
	OffPeakMax             *int64 `json:"off_peak_max" binding:"required"`
	PeakMin                *int64 `json:"peak_min" binding:"required"`
	PeakMax                *int64 `json:"peak_max" binding:"required"`
	PeakStart              string `json:"peak_start" binding:"required"`
	PeakEnd                string `json:"peak_end" binding:"required"`
	RefreshIntervalSeconds *int   `json:"refresh_interval_seconds" binding:"required"`
}

func (c siteConcurrencyConfigRequest) config() service.SiteConcurrencyConfig {
	return service.SiteConcurrencyConfig{Enabled: *c.Enabled, OffPeakMin: *c.OffPeakMin, OffPeakMax: *c.OffPeakMax, PeakMin: *c.PeakMin, PeakMax: *c.PeakMax, PeakStart: c.PeakStart, PeakEnd: c.PeakEnd, RefreshIntervalSeconds: *c.RefreshIntervalSeconds}
}

func (h *SettingHandler) GetSiteConcurrencySettings(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()
	config, err := h.settingService.GetSiteConcurrencyConfig(ctx)
	if err != nil {
		response.Error(c, 503, "Site concurrency settings unavailable")
		return
	}
	response.Success(c, config)
}
func (h *SettingHandler) UpdateSiteConcurrencySettings(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	var req siteConcurrencyConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid site concurrency settings")
		return
	}
	config := req.config()
	if err := config.Validate(); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()
	if err := h.settingService.SetSiteConcurrencyConfig(ctx, config); err != nil {
		response.Error(c, 503, "Failed to save site concurrency settings")
		return
	}
	saved, err := h.settingService.GetSiteConcurrencyConfig(ctx)
	if err != nil {
		response.Error(c, 503, "Site concurrency settings saved but unavailable to read")
		return
	}
	response.Success(c, saved)
}
func (h *SettingHandler) PreviewSiteConcurrency(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	var req struct {
		Config       *siteConcurrencyConfigRequest `json:"config" binding:"required"`
		PreviousBase *int64                        `json:"previous_base"`
		PreviousAt   string                        `json:"previous_at"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid preview settings")
		return
	}
	config := req.Config.config()
	if err := config.Validate(); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()
	preview, err := h.settingService.PreviewSiteConcurrency(ctx, service.SiteConcurrencyPreviewRequest{Config: config, PreviousBase: req.PreviousBase, PreviousAt: req.PreviousAt})
	if err != nil {
		response.Error(c, 503, "Site concurrency preview unavailable")
		return
	}
	response.Success(c, preview)
}
