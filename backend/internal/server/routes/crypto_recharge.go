package routes

import (
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func RegisterCryptoRechargeRoutes(v1 *gin.RouterGroup, h *handler.CryptoRechargeHandler, auth middleware.JWTAuthMiddleware, settings *service.SettingService, limiter *middleware.PanelRateLimiter) {
	if h == nil {
		return
	}
	group := v1.Group("/crypto-recharge", gin.HandlerFunc(auth), middleware.BackendModeUserGuard(settings), limiter.Global())
	group.GET("/availability", h.Availability)
	group.GET("/quote", h.Quote)
	group.GET("/orders", h.Orders)
	group.GET("/orders/history", h.OrderHistory)
	group.GET("/orders/active", h.CheckoutOrders)
	group.POST("/orders", h.CreateOrder)
	group.GET("/orders/:id", h.Order)
	v1.POST("/crypto-recharge/coinpayments/webhook/:profile", limiter.PublicIP(), h.CoinPaymentsWebhook)
}
