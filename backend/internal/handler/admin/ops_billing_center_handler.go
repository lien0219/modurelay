package admin

import (
	"database/sql"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// The capability preflight is always available to authenticated administrators.
 // It lets disabled and older deployments avoid a cascade of failing detail calls.
func (h *OpsHandler) GetBillingCenterCapabilities(c *gin.Context) {
    response.Success(c, gin.H{"enabled": os.Getenv("OPS_BILLING_CENTER_ENABLED") == "true"})
}

// Feature is off by default. Enable after migration/CI/canary verification.
// Requests on disabled installations do not touch the reconciliation tables.
func billingCenterEnabled(c *gin.Context) bool {
	if os.Getenv("OPS_BILLING_CENTER_ENABLED") == "true" {
		return true
	}
	response.Error(c, http.StatusNotFound, "Billing center disabled")
	return false
}
func (h *OpsHandler) ListBillingCenterFindings(c *gin.Context) {
	if !billingCenterEnabled(c) {
		return
	}
	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	if err != nil {
		response.BadRequest(c, "Invalid page")
		return
	}
	size, err := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if err != nil {
		response.BadRequest(c, "Invalid page size")
		return
	}
	result, err := h.opsService.ListBillingCenterFindings(c.Request.Context(), service.OpsBillingFindingFilter{
		Page: page, PageSize: size, State: c.DefaultQuery("state", "open"),
		Kind: c.Query("kind"), RequestID: strings.TrimSpace(c.Query("request_id")),
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}
func (h *OpsHandler) GetBillingCenterFinding(c *gin.Context) {
	if !billingCenterEnabled(c) {
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid finding ID")
		return
	}
	result, err := h.opsService.GetBillingCenterFinding(c.Request.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		response.Error(c, http.StatusNotFound, "Finding not found")
		return
	}
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}
func (h *OpsHandler) ListBillingCenterOperations(c *gin.Context) {
	if !billingCenterEnabled(c) {
		return
	}
	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	if err != nil {
		response.BadRequest(c, "Invalid page")
		return
	}
	size, err := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if err != nil {
		response.BadRequest(c, "Invalid page size")
		return
	}
	result, err := h.opsService.ListBillingCenterOperations(c.Request.Context(), service.OpsBillingOperationFilter{
		Page: page, PageSize: size, State: c.DefaultQuery("state", "all"),
		RequestID: strings.TrimSpace(c.Query("request_id")),
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}
func (h *OpsHandler) GetBillingCenterSummary(c *gin.Context) {
	if !billingCenterEnabled(c) {
		return
	}
	result, err := h.opsService.GetBillingCenterSummary(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}
func (h *OpsHandler) ListBillingCenterReviews(c *gin.Context) {
	if !billingCenterEnabled(c) {
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid finding ID")
		return
	}
	result, err := h.opsService.ListBillingCenterReviews(c.Request.Context(), id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}
func (h *OpsHandler) RecordBillingCenterReview(c *gin.Context) {
	if !billingCenterEnabled(c) {
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid finding ID")
		return
	}
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Error(c, http.StatusUnauthorized, "Authentication required")
		return
	}
	var body service.OpsBillingReviewInput
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, "Invalid review payload")
		return
	}
	if err := service.ValidateBillingReview(&body); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	if err := h.opsService.RecordBillingCenterReview(c.Request.Context(), id, subject.UserID, body); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			response.Error(c, http.StatusNotFound, "Finding not found")
		} else {
			response.ErrorFrom(c, err)
		}
		return
	}
	response.Success(c, gin.H{"state": "recorded"})
}

func (h *OpsHandler) ListBillingCenterReviewHistory(c *gin.Context) {
	if !billingCenterEnabled(c) {
		return
	}
	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	if err != nil {
		response.BadRequest(c, "Invalid page")
		return
	}
	size, err := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if err != nil {
		response.BadRequest(c, "Invalid page size")
		return
	}
	result, err := h.opsService.ListBillingCenterReviewHistory(c.Request.Context(), page, size)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}
