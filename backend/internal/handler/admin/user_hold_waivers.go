package admin

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *UserHandler) holdWaiverOperator(c *gin.Context) (service.AdminHoldWaivers, int64, int64) {
	_, actor, ok := h.holdOperator(c)
	if !ok {
		return nil, 0, 0
	}
	uid, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || uid <= 0 {
		response.BadRequest(c, "Invalid user")
		return nil, 0, 0
	}
	store, ok := h.adminService.(service.AdminHoldWaivers)
	if !ok {
		response.ErrorFrom(c, service.ErrBillingServiceUnavailable)
		return nil, 0, 0
	}
	return store, actor, uid
}

func (h *UserHandler) ListHoldWaivers(c *gin.Context) {
	store, _, uid := h.holdWaiverOperator(c)
	if store == nil {
		return
	}
	offset, ok := holdPageOffset(c)
	if !ok || !h.holdReads.acquire(c) {
		return
	}
	defer h.holdReads.release()
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	items, err := store.ListHoldWaivers(ctx, uid, offset)
	if err != nil {
		response.ErrorFrom(c, service.ErrBillingServiceUnavailable)
		return
	}
	response.Success(c, gin.H{"items": items[:min(len(items), 20)], "more": len(items) > 20})
}

func (h *UserHandler) WaiveBalanceHolds(c *gin.Context) {
	store, actor, uid := h.holdWaiverOperator(c)
	if store == nil {
		return
	}
	if !store.CanWaiveBalanceHolds() {
		response.Forbidden(c, "Platform waiver not authorized")
		return
	}
	var w service.HoldWaiverRequest
	if !decodeHoldBatch(c, &w) || !w.Valid() {
		response.BadRequest(c, "Invalid waiver selection or missing confirmation")
		return
	}
	if !h.verifyHoldOperator(c) {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	// This shared-cluster observation is a veto, never proof of non-use.
	// Check before opening the wallet transaction, so Redis cannot extend it.
	if w.ExceptionKind != "" && !h.checkExceptionDrain(ctx, c, uid) {
		return
	}
	receipt, err := store.WaiveBalanceHolds(ctx, actor, uid, w)
	if err != nil {
		response.Error(c, http.StatusConflict, "Waiver unconfirmed. Check receipts and refresh before retrying.")
		return
	}
	response.Success(c, receipt)
}

func (h *UserHandler) checkExceptionDrain(ctx context.Context, c *gin.Context, uid int64) bool {
	var info *service.UserLoadInfo
	if h.concurrencyService != nil {
		bounded, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		observed, err := h.concurrencyService.GetUsersLoadBatch(bounded, []service.UserWithConcurrency{{ID: uid}})
		if err == nil {
			info = observed[uid]
		}
	}
	if info == nil || info.UserID != uid || info.CurrentConcurrency < 0 || info.WaitingCount < 0 {
		response.ErrorWithDetails(c, http.StatusServiceUnavailable, "Cannot confirm wallet activity", "HOLD_ACTIVITY_UNAVAILABLE", nil)
		return false
	}
	if info.CurrentConcurrency != 0 || info.WaitingCount != 0 {
		response.ErrorWithDetails(c, http.StatusConflict, "Wallet has active or waiting requests", "HOLD_ACTIVITY_BUSY", nil)
		return false
	}
	return true
}
