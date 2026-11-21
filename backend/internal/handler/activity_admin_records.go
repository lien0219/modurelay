package handler

import (
	"strconv"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *ActivityHandler) AdminRecords(c *gin.Context) {
	filter := service.ActivityAdminRecordFilter{
		Kind: c.Query("kind"), Search: c.Query("search"), MinAmount: c.Query("min_amount"), MaxAmount: c.Query("max_amount"),
		RechargeSource: c.Query("recharge_source"), UserStatus: c.Query("user_status"), RewardResult: c.Query("reward_result"),
		MinTotalRecharged: c.Query("min_total_recharged"), MaxTotalRecharged: c.Query("max_total_recharged"),
		SortBy: c.Query("sort_by"), SortOrder: c.Query("sort_order"),
	}
	for key, target := range map[string]*int{"page": &filter.Page, "page_size": &filter.PageSize} {
		if raw, exists := c.GetQuery(key); exists {
			value, err := strconv.Atoi(raw)
			if err != nil || value <= 0 {
				response.BadRequest(c, "Invalid activity record pagination")
				return
			}
			*target = value
		}
	}
	if raw, exists := c.GetQuery("activity_id"); exists {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			response.BadRequest(c, "Invalid activity filter")
			return
		}
		filter.ActivityID = id
	}
	for key, target := range map[string]**time.Time{"start_time": &filter.StartTime, "end_time": &filter.EndTime} {
		if raw, exists := c.GetQuery(key); exists {
			value, err := time.Parse(time.RFC3339Nano, raw)
			if err != nil {
				response.BadRequest(c, "Invalid activity record time range")
				return
			}
			*target = &value
		}
	}
	page, err := h.service.AdminRecords(c.Request.Context(), filter)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, page)
}

func (h *ActivityHandler) AdminRecordDetail(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid activity record id")
		return
	}
	row, err := h.service.AdminRecordDetail(c.Request.Context(), c.Param("kind"), id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, row)
}

func (h *ActivityHandler) AdminRecordRecharges(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid activity record id")
		return
	}
	filter := service.ActivityAdminRechargeFilter{Source: c.Query("source")}
	for key, target := range map[string]*int{"page": &filter.Page, "page_size": &filter.PageSize} {
		if raw, exists := c.GetQuery(key); exists {
			value, err := strconv.Atoi(raw)
			if err != nil || value <= 0 {
				response.BadRequest(c, "Invalid activity recharge pagination")
				return
			}
			*target = value
		}
	}
	page, err := h.service.AdminRecordRecharges(c.Request.Context(), c.Param("kind"), id, filter)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, page)
}
