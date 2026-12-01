package handler

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/cryptorecharge"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func (h *CryptoRechargeHandler) interactiveAdmin(c *gin.Context) (int64, *cryptorecharge.Control) {
	who, ok := cryptoRechargeUser(c)
	if !ok {
		return 0, nil
	}
	role, _ := middleware.GetUserRoleFromContext(c)
	if role != service.RoleAdmin || c.GetString("auth_method") != service.AuditAuthMethodJWT {
		response.ErrorWithDetails(c, http.StatusForbidden, "A signed-in administrator is required", "chain_admin_session_required", nil)
		return 0, nil
	}
	control := h.service.Control()
	if control == nil {
		cryptoRechargeError(c, cryptorecharge.ErrNotReady)
		return 0, nil
	}
	return who.UserID, control
}

func (h *CryptoRechargeHandler) requireStepUp(c *gin.Context) bool {
	if h.totp == nil || h.users == nil {
		middleware.AbortWithError(c, http.StatusServiceUnavailable, "STEP_UP_UNAVAILABLE", "Step-up verification service unavailable")
		return false
	}
	return middleware.EnforceStepUpAlways(c, h.totp, h.users)
}

func chainProfileID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("profile"))
	if err != nil || id == uuid.Nil {
		cryptoRechargeError(c, cryptorecharge.ErrConfigInvalid)
		return uuid.Nil, false
	}
	return id, true
}

func (h *CryptoRechargeHandler) AdminState(c *gin.Context) {
	_, control := h.interactiveAdmin(c)
	if control == nil {
		return
	}
	state, err := control.AdminState(c.Request.Context())
	if !cryptoRechargeError(c, err) {
		response.Success(c, state)
	}
}

func (h *CryptoRechargeHandler) AdminOrders(c *gin.Context) {
	_, control := h.interactiveAdmin(c)
	if control == nil {
		return
	}
	var user int64
	if raw := c.Query("user_id"); raw != "" {
		result, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || result <= 0 {
			cryptoRechargeError(c, cryptorecharge.ErrConfigInvalid)
			return
		}
		user = result
	}
	var id uuid.UUID
	if raw := c.Query("order_id"); raw != "" {
		var err error
		id, err = uuid.Parse(raw)
		if err != nil || id == uuid.Nil {
			cryptoRechargeError(c, cryptorecharge.ErrConfigInvalid)
			return
		}
	}
	orders, err := control.AdminOrders(c.Request.Context(), user, id, c.Query("status"))
	if !cryptoRechargeError(c, err) {
		response.Success(c, orders)
	}
}

func (h *CryptoRechargeHandler) AdminOrderHistory(c *gin.Context) {
	_, control := h.interactiveAdmin(c)
	if control == nil {
		return
	}
	page, size := response.ParsePagination(c)
	filter := cryptorecharge.HistoryFilter{Page: page, PageSize: size, Status: c.Query("status"), Network: c.Query("network"), Provider: c.Query("provider"), Keyword: c.Query("q")}
	orders, total, err := control.AdminOrderHistory(c.Request.Context(), filter)
	if !cryptoRechargeError(c, err) {
		response.Paginated(c, orders, total, page, size)
	}
}

func (h *CryptoRechargeHandler) AdminOrderDetail(c *gin.Context) {
	_, control := h.interactiveAdmin(c)
	if control == nil {
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil || id == uuid.Nil {
		cryptoRechargeError(c, cryptorecharge.ErrNotFound)
		return
	}
	order, err := control.AdminOrderDetail(c.Request.Context(), id)
	if !cryptoRechargeError(c, err) {
		response.Success(c, order)
	}
}

func (h *CryptoRechargeHandler) ReconcileOrder(c *gin.Context) {
	actor, control := h.interactiveAdmin(c)
	if control == nil || !h.requireStepUp(c) {
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil || id == uuid.Nil {
		cryptoRechargeError(c, cryptorecharge.ErrNotFound)
		return
	}
	if !cryptoRechargeError(c, control.ScheduleReconcile(c.Request.Context(), actor, id)) {
		response.Success(c, nil)
	}
}

func (h *CryptoRechargeHandler) AdminDashboard(c *gin.Context) {
	_, control := h.interactiveAdmin(c)
	if control == nil {
		return
	}
	days := 30
	if raw := c.Query("days"); raw != "" {
		var err error
		days, err = strconv.Atoi(raw)
		if err != nil {
			cryptoRechargeError(c, cryptorecharge.ErrOrderFilter)
			return
		}
	}
	stats, err := control.Dashboard(c.Request.Context(), days, c.Query("timezone"))
	if !cryptoRechargeError(c, err) {
		response.Success(c, stats)
	}
}

func (h *CryptoRechargeHandler) SaveProfile(c *gin.Context) {
	actor, control := h.interactiveAdmin(c)
	if control == nil || !h.requireStepUp(c) {
		return
	}
	var in cryptorecharge.ProfileInput
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
	if err := c.ShouldBindJSON(&in); err != nil {
		cryptoRechargeError(c, cryptorecharge.ErrConfigInvalid)
		return
	}
	result, err := control.SaveProfile(c.Request.Context(), actor, in)
	if !cryptoRechargeError(c, err) {
		response.Success(c, result)
	}
}

func (h *CryptoRechargeHandler) VerifyProfile(c *gin.Context) {
	actor, control := h.interactiveAdmin(c)
	if control == nil {
		return
	}
	id, ok := chainProfileID(c)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 18*time.Second)
	defer cancel()
	if !cryptoRechargeError(c, control.VerifyProfile(ctx, actor, id)) {
		response.Success(c, nil)
	}
}

func (h *CryptoRechargeHandler) AdoptLegacyOKX(c *gin.Context) {
	actor, control := h.interactiveAdmin(c)
	if control == nil || !h.requireStepUp(c) {
		return
	}
	id, ok := chainProfileID(c)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 12*time.Second)
	defer cancel()
	if !cryptoRechargeError(c, control.AdoptLegacyOKX(ctx, actor, id)) {
		response.Success(c, nil)
	}
}

func (h *CryptoRechargeHandler) SetAdmission(c *gin.Context) {
	actor, control := h.interactiveAdmin(c)
	if control == nil {
		return
	}
	var in struct {
		Mode    string    `json:"mode"`
		Profile uuid.UUID `json:"profile_id"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1024)
	if err := c.ShouldBindJSON(&in); err != nil || (in.Mode != "off" && in.Mode != "pilot" && in.Mode != "public") || (in.Mode != "off" && in.Profile == uuid.Nil) {
		cryptoRechargeError(c, cryptorecharge.ErrConfigInvalid)
		return
	}
	// Stop is deliberately not blocked by a TOTP outage or fresh login check.
	if in.Mode != "off" && !h.requireStepUp(c) {
		return
	}
	if !cryptoRechargeError(c, control.SetAdmission(c.Request.Context(), actor, in.Profile, in.Mode)) {
		response.Success(c, nil)
	}
}

func (h *CryptoRechargeHandler) CoinPaymentsWebhook(c *gin.Context) {
	if h.service.Control() == nil {
		c.Status(http.StatusNotFound)
		return
	}
	if c.Request.URL.RawQuery != "" {
		cryptoRechargeError(c, cryptorecharge.ErrInvalidWebhook)
		return
	}
	id, ok := chainProfileID(c)
	if !ok {
		return
	}
	payload, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10))
	if err != nil || len(payload) == 0 {
		cryptoRechargeError(c, cryptorecharge.ErrInvalidWebhook)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
	defer cancel()
	if !cryptoRechargeError(c, h.service.Control().Webhook(ctx, id, c.Request.Header, payload)) {
		c.Status(http.StatusNoContent)
	}
}
