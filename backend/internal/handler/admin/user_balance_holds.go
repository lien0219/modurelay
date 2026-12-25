package admin

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// Limit expensive diagnostics, never payment writes, TOTP or receipt reads.
// A process-wide budget bounds the primary load even across many operators.
type holdReadGate struct {
	mu             sync.Mutex
	active, starts int
	window         time.Time
}

func (g *holdReadGate) acquire(c *gin.Context) bool {
	g.mu.Lock()
	if time.Since(g.window) >= time.Second {
		g.starts = 0
		g.window = time.Now()
	}
	if g.active >= 2 || g.starts >= 8 {
		g.mu.Unlock()
		c.Header("Retry-After", "1")
		response.Error(c, http.StatusTooManyRequests, "Hold inspection busy. Retry in a moment.")
		return false
	}
	g.active++
	g.starts++
	g.mu.Unlock()
	return true
}
func (g *holdReadGate) release() { g.mu.Lock(); g.active--; g.mu.Unlock() }

// Financial review is for an authenticated human administrator only. Do not
// inherit read or release permissions from ordinary balance-history keys.
func (h *UserHandler) holdOperator(c *gin.Context) (service.AdminBalanceHolds, int64, bool) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	role, _ := middleware.GetUserRoleFromContext(c)
	if !ok || subject.UserID <= 0 || role != service.RoleAdmin || c.GetString("auth_method") != service.AuditAuthMethodJWT || adminaccess.RestrictedFromContext(c.Request.Context()) != nil {
		response.Forbidden(c, "Interactive administrator access required")
		return nil, 0, false
	}
	store, ok := h.adminService.(service.AdminBalanceHolds)
	if !ok {
		response.ErrorFrom(c, service.ErrBillingServiceUnavailable)
		return nil, 0, false
	}
	c.Header("Cache-Control", "no-store")
	return store, subject.UserID, true
}

func holdPageOffset(c *gin.Context) (int, bool) {
	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	if err != nil || page < 1 || page > 10000 {
		response.BadRequest(c, "Invalid page")
		return 0, false
	}
	return (page - 1) * 20, true
}

func (h *UserHandler) BalanceHoldAlerts(c *gin.Context) {
	store, _, ok := h.holdOperator(c)
	if !ok {
		return
	}
	offset, ok := holdPageOffset(c)
	if !ok {
		return
	}
	// Keep the original aged-only scope for older callers. The inventory view
	// explicitly requests all wallets, including those with only recent holds.
	query := service.HoldAlertQuery{Offset: offset}
	switch c.DefaultQuery("scope", "aged") {
	case "all":
		query.IncludeRecent = true
	case "aged":
	default:
		response.BadRequest(c, "Invalid hold scope")
		return
	}
	if raw, set := c.GetQuery("user_id"); set {
		uid, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || uid <= 0 {
			response.BadRequest(c, "Invalid user")
			return
		}
		query.UserID = uid
	}
	if !h.holdReads.acquire(c) {
		return
	}
	defer h.holdReads.release()
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	alerts, err := store.BalanceHoldAlerts(ctx, query)
	if err != nil {
		response.ErrorFrom(c, service.ErrBillingServiceUnavailable)
		return
	}
	_, enabled := h.holdBatches()
	data := gin.H{"items": alerts[:min(len(alerts), 20)], "more": len(alerts) > 20, "batches_enabled": enabled}
	if len(alerts) > 0 {
		data["total_users"] = alerts[0].TotalUsers
	} else if offset == 0 {
		data["total_users"] = 0
	}
	if enabled {
		if sample, ok := service.RecentHoldPatrol(); ok {
			data["patrol"] = sample
		}
	}
	response.Success(c, data)
}

func (h *UserHandler) BalanceHoldDetails(c *gin.Context) {
	store, _, ok := h.holdOperator(c)
	if !ok {
		return
	}
	uid, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || uid <= 0 {
		response.BadRequest(c, "Invalid user")
		return
	}
	offset, ok := holdPageOffset(c)
	if !ok {
		return
	}
	if !h.holdReads.acquire(c) {
		return
	}
	defer h.holdReads.release()
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	page, err := store.BalanceHoldDetails(ctx, uid, offset, c.Query("source") == "postgres")
	if err != nil {
		response.ErrorFrom(c, service.ErrBillingServiceUnavailable)
		return
	}
	if provider, ok := h.adminService.(service.AdminHoldWaivers); ok && page.Mode == "postgres" {
		page.WaiverHistory = true
		if provider.CanWaiveBalanceHolds() {
			page.WaiverID = uuid.NewString()
		}
	}
	response.Success(c, page)
}

func (h *UserHandler) ApproveBalanceHold(c *gin.Context) {
	store, actor, ok := h.holdOperator(c)
	if !ok {
		return
	}
	uid, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || uid <= 0 {
		response.BadRequest(c, "Invalid user")
		return
	}
	id, err := uuid.Parse(c.Param("reservation_id"))
	if err != nil || id == uuid.Nil {
		response.BadRequest(c, "Invalid hold")
		return
	}
	var approval service.BalanceHoldApproval
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&approval) != nil || decoder.Decode(new(any)) != io.EOF || len(approval.Snapshot) != 64 || !approval.ConfirmDrained || approval.ErrorID <= 0 || approval.Reference == "" || approval.AmountUSD == "" || approval.GatewayRequestID == "" || (approval.Kind != "confirmed_not_sent" && approval.Kind != "provider_confirmed_unbilled") {
		response.BadRequest(c, "Invalid proof or missing drain confirmation")
		return
	}
	if !h.verifyHoldOperator(c) {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	if err = store.ApproveBalanceHold(ctx, uid, id, actor, approval); err != nil {
		response.Error(c, http.StatusConflict, "Release unconfirmed. Refresh and check the audit before retrying.")
		return
	}
	response.Success(c, gin.H{"reservation_id": id, "released": true})
}

func (h *UserHandler) verifyHoldOperator(c *gin.Context) bool {
	if h.totpService == nil || h.userService == nil {
		response.Forbidden(c, "Step-up verification unavailable")
		return false
	}
	return middleware.EnforceStepUpAlways(c, h.totpService, h.userService)
}
