package admin

import (
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

func billingHistoryPaging(c *gin.Context) (int, int, bool) {
	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	if err != nil {
		response.BadRequest(c, "Invalid page")
		return 0, 0, false
	}
	size, err := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if err != nil {
		response.BadRequest(c, "Invalid page size")
		return 0, 0, false
	}
	if page < 1 || size < 1 || size > 100 {
		response.BadRequest(c, "Invalid pagination")
		return 0, 0, false
	}
	return page, size, true
}

func (h *OpsHandler) ListBillingCenterLedgerFindings(c *gin.Context) {
	if !h.billingCenterReady(c) {
		return
	}
	page, size, ok := billingHistoryPaging(c)
	if !ok {
		return
	}
	result, err := h.opsService.ListBillingCenterLedgerFindings(c.Request.Context(), page, size)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}
func (h *OpsHandler) ListBillingCenterRecordingGaps(c *gin.Context) {
	if !h.billingCenterReady(c) {
		return
	}
	page, size, ok := billingHistoryPaging(c)
	if !ok {
		return
	}
	result, err := h.opsService.ListBillingCenterRecordingGaps(c.Request.Context(), page, size)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}


func (h *OpsHandler) GetBillingCenterHealth(c *gin.Context) {
	if !h.billingCenterReady(c) {
		return
	}
	result, err := h.opsService.GetBillingCenterHealth(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}
