package handler

import (
	"errors"
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/cryptorecharge"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type CryptoRechargeHandler struct {
	service *cryptorecharge.Service
	totp    *service.TotpService
	users   *service.UserService
}

func NewCryptoRechargeHandler(s *cryptorecharge.Service, totp *service.TotpService, users *service.UserService) *CryptoRechargeHandler {
	return &CryptoRechargeHandler{service: s, totp: totp, users: users}
}

func (h *CryptoRechargeHandler) Availability(c *gin.Context) {
	user, ok := cryptoRechargeUser(c)
	if !ok {
		return
	}
	value, err := h.service.Availability(c.Request.Context(), user.UserID)
	if cryptoRechargeError(c, err) {
		return
	}
	response.Success(c, value)
}

func (h *CryptoRechargeHandler) Quote(c *gin.Context) {
	user, ok := cryptoRechargeUser(c)
	if !ok {
		return
	}
	value, err := h.service.Quote(c.Request.Context(), user.UserID, c.Query("amount_cny"), c.Query("network"))
	if cryptoRechargeError(c, err) {
		return
	}
	response.Success(c, value)
}

func (h *CryptoRechargeHandler) CreateOrder(c *gin.Context) {
	user, ok := cryptoRechargeUser(c)
	if !ok {
		return
	}
	var input struct {
		Amount    string `json:"amount_cny" binding:"required"`
		RequestID string `json:"request_id" binding:"required"`
		QuoteID   string `json:"quote_id" binding:"required"`
		Network   string `json:"network"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2048)
	if err := c.ShouldBindJSON(&input); err != nil {
		cryptoRechargeError(c, cryptorecharge.ErrInvalidAmount)
		return
	}
	order, err := h.service.CreateOrder(c.Request.Context(), user.UserID, input.Amount, input.RequestID, input.QuoteID, input.Network)
	if cryptoRechargeError(c, err) {
		return
	}
	response.Success(c, order)
}

func (h *CryptoRechargeHandler) Orders(c *gin.Context) {
	user, ok := cryptoRechargeUser(c)
	if !ok {
		return
	}
	orders, err := h.service.Orders(c.Request.Context(), user.UserID)
	if cryptoRechargeError(c, err) {
		return
	}
	response.Success(c, orders)
}

func (h *CryptoRechargeHandler) OrderHistory(c *gin.Context) {
	user, ok := cryptoRechargeUser(c)
	if !ok {
		return
	}
	page, size := response.ParsePagination(c)
	orders, total, err := h.service.OrderHistory(c.Request.Context(), user.UserID, cryptorecharge.HistoryFilter{Page: page, PageSize: size, Status: c.Query("status"), Network: c.Query("network")})
	if !cryptoRechargeError(c, err) {
		response.Paginated(c, orders, total, page, size)
	}
}

func (h *CryptoRechargeHandler) CheckoutOrders(c *gin.Context) {
	user, ok := cryptoRechargeUser(c)
	if !ok {
		return
	}
	var selected uuid.UUID
	if raw := c.Query("order_id"); raw != "" {
		var err error
		selected, err = uuid.Parse(raw)
		if err != nil || selected == uuid.Nil {
			cryptoRechargeError(c, cryptorecharge.ErrOrderFilter)
			return
		}
	}
	orders, err := h.service.CheckoutOrders(c.Request.Context(), user.UserID, selected)
	if !cryptoRechargeError(c, err) {
		response.Success(c, orders)
	}
}

func (h *CryptoRechargeHandler) Order(c *gin.Context) {
	user, ok := cryptoRechargeUser(c)
	if !ok {
		return
	}
	order, err := h.service.Order(c.Request.Context(), user.UserID, c.Param("id"))
	if cryptoRechargeError(c, err) {
		return
	}
	response.Success(c, order)
}

func cryptoRechargeUser(c *gin.Context) (middleware.AuthSubject, bool) {
	c.Header("Cache-Control", "no-store")
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "authentication required")
		return middleware.AuthSubject{}, false
	}
	return subject, true
}

func cryptoRechargeError(c *gin.Context, err error) bool {
	if err == nil {
		return false
	}
	var status int
	var reason string
	switch {
	case errors.Is(err, cryptorecharge.ErrDisabled):
		status, reason = http.StatusForbidden, "crypto_disabled"
	case errors.Is(err, cryptorecharge.ErrInvalidAmount):
		status, reason = http.StatusBadRequest, "invalid_amount"
	case errors.Is(err, cryptorecharge.ErrNetworkUnavailable):
		status, reason = http.StatusBadRequest, "network_unavailable"
	case errors.Is(err, cryptorecharge.ErrBelowNetworkMin):
		status, reason = http.StatusBadRequest, "below_network_min"
	case errors.Is(err, cryptorecharge.ErrNotFound):
		status, reason = http.StatusNotFound, "order_not_found"
	case errors.Is(err, cryptorecharge.ErrQuoteChanged):
		status, reason = http.StatusConflict, "quote_changed"
	case errors.Is(err, cryptorecharge.ErrActiveOrder):
		status, reason = http.StatusConflict, "active_order"
	case errors.Is(err, cryptorecharge.ErrIdempotencyConflict):
		status, reason = http.StatusConflict, "request_conflict"
	case errors.Is(err, cryptorecharge.ErrRateUnavailable):
		status, reason = http.StatusServiceUnavailable, "rate_unavailable"
	case errors.Is(err, cryptorecharge.ErrOrderFilter):
		status, reason = http.StatusBadRequest, "invalid_order_filter"
	case errors.Is(err, cryptorecharge.ErrReconcileNotAvailable):
		status, reason = http.StatusConflict, "reconcile_unavailable"
	case errors.Is(err, cryptorecharge.ErrConfigInvalid):
		status, reason = http.StatusBadRequest, "invalid_profile"
	case errors.Is(err, cryptorecharge.ErrVaultUnavailable):
		status, reason = http.StatusServiceUnavailable, "credential_storage_unavailable"
	case errors.Is(err, cryptorecharge.ErrVerificationRequired):
		status, reason = http.StatusConflict, "profile_verification_required"
	case errors.Is(err, cryptorecharge.ErrLiveTrialRequired):
		status, reason = http.StatusConflict, "live_trial_required"
	case errors.Is(err, cryptorecharge.ErrDailyLimit):
		status, reason = http.StatusTooManyRequests, "daily_limit_reached"
	case errors.Is(err, cryptorecharge.ErrPayerEmail):
		status, reason = http.StatusBadRequest, "payer_email_required"
	case errors.Is(err, cryptorecharge.ErrInvalidWebhook):
		status, reason = http.StatusUnauthorized, "invalid_webhook"
	case errors.Is(err, cryptorecharge.ErrNotReady):
		status, reason = http.StatusServiceUnavailable, "reconciliation_unavailable"
	case errors.Is(err, cryptorecharge.ErrAddressesFull):
		status, reason = http.StatusServiceUnavailable, "addresses_full"
	default:
		status, reason = http.StatusInternalServerError, "request_failed"
	}
	response.ErrorWithDetails(c, status, reason, reason, nil)
	return true
}
