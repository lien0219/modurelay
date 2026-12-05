package routes

import (
	"context"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

// RegisterUserRoutes 注册用户相关路由（需要认证）
func RegisterUserRoutes(
	v1 *gin.RouterGroup,
	h *handler.Handlers,
	jwtAuth middleware.JWTAuthMiddleware,
	auditLog middleware.AuditLogMiddleware,
	settingService *service.SettingService,
	panelRateLimiter *middleware.PanelRateLimiter,
	cfg *config.Config,
) {
	if h != nil && h.Totp != nil {
		h.Totp.SetSettingService(settingService)
	}
	if h.SMS != nil {
		v1.POST("/sms/webhooks/:provider", h.SMS.Webhook)
		// Service icons are deliberately provider-neutral on the user surface.
		// The handler resolves the catalog internally and never exposes the
		// upstream provider name in a browser-visible URL.
		v1.GET("/sms/service-icons/:service", h.SMS.ServiceIcon)
	}
	authenticated := v1.Group("")
	authenticated.Use(gin.HandlerFunc(jwtAuth))
	authenticated.Use(middleware.BackendModeUserGuard(settingService))
	// 面板全局按用户限流：防止单个账号高频刷接口打爆数据库
	authenticated.Use(panelRateLimiter.Global())
	// 用户管理面变更类操作入审计（含 TOTP 启用/禁用、step-up 验证、密码修改等安全事件）
	authenticated.Use(gin.HandlerFunc(auditLog))
	authenticated.GET("/site-concurrency", h.Setting.GetSiteConcurrency)
	{
		// 用户接口
		user := authenticated.Group("/user")
		{
			if h.SupportTickets != nil {
				user.GET("/tickets", h.SupportTickets.ListUser)
				user.POST("/tickets", h.SupportTickets.CreateUser)
				user.GET("/tickets/:id", h.SupportTickets.GetUser)
				user.GET("/tickets/:id/attachments/:attachmentId", h.SupportTickets.GetUserAttachment)
				user.POST("/tickets/:id/messages", h.SupportTickets.ReplyUser)
				user.POST("/tickets/:id/close", h.SupportTickets.CloseUser)
			}
			user.GET("/profile", h.User.GetProfile)
			if h.MCPOAuth != nil {
				user.GET("/mcp/config", h.MCPOAuth.ConnectionConfig)
				user.GET("/mcp/grants", h.MCPOAuth.ListGrants)
				user.DELETE("/mcp/grants/:id", h.MCPOAuth.RevokeGrant)
				user.GET("/mcp/authorize", h.MCPOAuth.Preview)
				user.POST("/mcp/authorize", h.MCPOAuth.Decide)
			}
			user.PUT("/password", h.User.ChangePassword)
			user.PUT("", h.User.UpdateProfile)
			user.GET("/aff", h.User.GetAffiliate)
			user.POST("/aff/transfer", h.User.TransferAffiliateQuota)
			user.POST("/account-bindings/email/send-code", h.User.SendEmailBindingCode)
			user.POST("/account-bindings/email", h.User.BindEmailIdentity)
			user.DELETE("/account-bindings/:provider", h.User.UnbindIdentity)
			user.POST("/auth-identities/bind/start", h.User.StartIdentityBinding)
			user.GET("/api-keys/:id/usage/daily", panelRateLimiter.Heavy(), h.Usage.GetMyAPIKeyDailyUsage)
			user.GET("/platform-quotas", h.User.GetMyPlatformQuotas)

			// 通知邮箱管理
			notifyEmail := user.Group("/notify-email")
			{
				notifyEmail.POST("/send-code", h.User.SendNotifyEmailCode)
				notifyEmail.POST("/verify", h.User.VerifyNotifyEmail)
				notifyEmail.PUT("/toggle", h.User.ToggleNotifyEmail)
				notifyEmail.DELETE("", h.User.RemoveNotifyEmail)
			}

			// TOTP 双因素认证
			totp := user.Group("/totp")
			{
				totp.GET("/status", h.Totp.GetStatus)
				totp.GET("/verification-method", h.Totp.GetVerificationMethod)
				totp.POST("/send-code", h.Totp.SendVerifyCode)
				totp.POST("/setup", h.Totp.InitiateSetup)
				totp.POST("/enable", h.Totp.Enable)
				totp.POST("/disable", h.Totp.Disable)
				// 敏感操作二次验证：授予当前会话一段时间的 step-up 权限
				totp.POST("/step-up", h.Totp.StepUp)
			}

			passkeys := user.Group("/passkeys")
			{
				passkeys.GET("", h.Passkey.List)
				passkeys.POST("/register/begin", h.Passkey.BeginRegistration)
				passkeys.POST("/register/finish", h.Passkey.FinishRegistration)
				passkeys.PATCH("/:id", h.Passkey.Rename)
				passkeys.DELETE("/:id", h.Passkey.Delete)
			}
		}

		// API Key管理
		keys := authenticated.Group("/keys")
		{
			keys.GET("", h.APIKey.List)
			keys.GET("/:id", h.APIKey.GetByID)
			keys.POST("", h.APIKey.Create)
			keys.PUT("/:id", h.APIKey.Update)
			keys.DELETE("/:id", h.APIKey.Delete)
		}

		// 用户可用分组（非管理员接口）
		groups := authenticated.Group("/groups")
		{
			groups.GET("/available", h.APIKey.GetAvailableGroups)
			groups.GET("/rates", h.APIKey.GetUserGroupRates)
		}

		// 用户可用渠道（非管理员接口）
		channels := authenticated.Group("/channels")
		{
			channels.GET("/available", h.AvailableChannel.List)
		}

		// 使用记录（聚合统计属重查询，叠加更严格的按用户限流）
		usage := authenticated.Group("/usage")
		usage.Use(panelRateLimiter.Heavy())
		{
			usage.GET("", h.Usage.List)
			usage.GET("/errors", h.Usage.ListErrors)
			usage.GET("/errors/:id", h.Usage.GetErrorDetail)
			usage.GET("/:id", h.Usage.GetByID)
			usage.GET("/stats", h.Usage.Stats)
			// User dashboard endpoints
			usage.GET("/dashboard/stats", h.Usage.DashboardStats)
			usage.GET("/dashboard/trend", h.Usage.DashboardTrend)
			usage.GET("/dashboard/models", h.Usage.DashboardModels)
			usage.GET("/dashboard/snapshot-v2", h.Usage.DashboardSnapshotV2)
			usage.POST("/dashboard/api-keys-usage", h.Usage.DashboardAPIKeysUsage)
		}

		// 公告（用户可见）
		announcements := authenticated.Group("/announcements")
		{
			announcements.GET("", h.Announcement.List)
			announcements.POST("/:id/read", h.Announcement.MarkRead)
		}

		resources := authenticated.Group("/resource-center")
		{
			resources.GET("/config", h.ResourceCenter.Config)
			resources.GET("/categories", h.ResourceCenter.Categories)
			resources.GET("/posts", h.ResourceCenter.ListPosts)
			resources.GET("/posts/:id", h.ResourceCenter.GetPost)
			resources.GET("/posts/:id/comments", h.ResourceCenter.ListComments)
			resources.POST("/posts", h.ResourceCenter.CreatePost)
			resources.DELETE("/posts/:id", h.ResourceCenter.DeleteOwnPost)
			resources.POST("/posts/:id/comments", h.ResourceCenter.CreateComment)
			resources.DELETE("/comments/:id", h.ResourceCenter.DeleteOwnComment)
			resources.POST("/posts/:id/like", h.ResourceCenter.TogglePostLike)
			resources.POST("/comments/:id/like", h.ResourceCenter.ToggleCommentLike)
			resources.GET("/notifications", h.ResourceCenter.Notifications)
			resources.POST("/notifications/read-all", h.ResourceCenter.MarkAllNotificationsRead)
			resources.POST("/notifications/:id/read", h.ResourceCenter.MarkNotificationRead)
		}

		activities := authenticated.Group("/activities")
		{
			activities.GET("", h.Activity.List)
			activities.GET("/rewards", h.Activity.Rewards)
			activities.GET("/:slug", h.Activity.Detail)
			activities.POST("/:slug/draw", h.Activity.Draw)
			activities.POST("/:slug/claim", h.Activity.Claim)
		}

		if h.Canvas != nil {
			canvas := authenticated.Group("/canvas")
			{
				canvas.POST("/models/fetch", panelRateLimiter.Heavy(), h.Canvas.FetchModels)
				canvas.GET("/upstream", h.Canvas.ProxyProvider)
				canvas.POST("/upstream", middleware.RequestBodyLimit(cfg.Gateway.MaxBodySize), h.Canvas.ProxyProvider)
				canvas.GET("/projects", h.Canvas.List)
				canvas.POST("/projects", h.Canvas.Create)
				canvas.GET("/projects/:id", h.Canvas.Get)
				canvas.PUT("/projects/:id", h.Canvas.Save)
				canvas.DELETE("/projects/:id", h.Canvas.Delete)
				canvas.GET("/projects/:id/revisions", h.Canvas.Revisions)
				canvas.POST("/projects/:id/checkpoints", h.Canvas.Checkpoint)
				canvas.POST("/projects/:id/revisions/:revision_id/restore", h.Canvas.Restore)
				canvas.POST("/projects/:id/assets", h.Canvas.Upload)
				canvas.POST("/projects/:id/assets/from-task", h.Canvas.Promote)
			}
			canvasAssets := authenticated.Group("/canvas/assets")
			{
				canvasAssets.GET("/:id/url", h.Canvas.AssetURL)
				canvasAssets.DELETE("/:id", h.Canvas.DeleteAsset)
			}
		}

		if h.PlanCatalog != nil {
			authenticated.GET("/plan-catalog", h.PlanCatalog.List)
		}

		if h.SMS != nil {
			sms := authenticated.Group("/sms")
			sms.Use(smsFeatureGuard(h.SMS))
			sms.GET("/settings", h.SMS.Settings)
			sms.GET("/services", h.SMS.Services)
			sms.GET("/providers", h.SMS.Providers)
			sms.GET("/recent-successes", h.SMS.RecentSuccesses)
			sms.GET("/providers/:provider/services", h.SMS.ProviderServices)
			sms.GET("/countries", h.SMS.Countries)
			sms.GET("/providers/:provider/services/:service/countries", h.SMS.ServiceCountries)
			sms.GET("/providers/:provider/services/:service/countries/:country/operators", h.SMS.ProviderOperators)
			sms.GET("/quotes", h.SMS.Quotes)
			sms.POST("/orders", h.SMS.Purchase)
			sms.POST("/orders/batch", h.SMS.PurchaseBatch)
			sms.GET("/orders", h.SMS.Orders)
			sms.GET("/orders/:id", h.SMS.Order)
			sms.POST("/orders/:id/cancel", h.SMS.Cancel)
			sms.POST("/orders/:id/resend", h.SMS.Resend)
			sms.GET("/orders/:id/refund-status", h.SMS.RefundStatus)
			sms.GET("/rentals", h.SMS.Orders)
			sms.GET("/rentals/:id", h.SMS.Order)
			sms.GET("/rentals/:id/constraints", h.SMS.RentalConstraints)
			sms.GET("/rentals/:id/services", h.SMS.RentalServiceOptions)
			sms.POST("/rentals/:id/services/quotes", h.SMS.RentalServiceQuote)
			sms.POST("/rentals/:id/services", h.SMS.AddRentalService)
			sms.POST("/rentals/:id/restore-quote", h.SMS.RentalRestoreQuote)
			sms.POST("/rentals/:id/restore", h.SMS.RestoreRental)
			sms.POST("/rentals/:id/extend", h.SMS.ExtendRental)
		}

		if h.Email != nil {
			email := authenticated.Group("/email")
			email.Use(emailFeatureGuard(h.Email))
			email.GET("/services", h.Email.Services)
			email.GET("/quotes", h.Email.Quotes)
			email.POST("/orders", h.Email.Purchase)
			email.GET("/orders", h.Email.Orders)
			email.GET("/orders/:id", h.Email.Order)
			email.POST("/orders/:id/sync", h.Email.Sync)
			email.POST("/orders/:id/cancel", h.Email.Cancel)
			email.GET("/orders/:id/refund-status", h.Email.RefundStatus)
		}
		if h.VerificationRecords != nil {
			authenticated.GET("/verification-records", h.VerificationRecords.List)
			authenticated.GET("/verification-records/options", h.VerificationRecords.Options)
		}

		// 卡密兑换
		redeem := authenticated.Group("/redeem")
		{
			redeem.POST("", h.Redeem.Redeem)
			redeem.GET("/history", h.Redeem.GetHistory)
		}

		// 用户订阅
		subscriptions := authenticated.Group("/subscriptions")
		{
			subscriptions.GET("", h.Subscription.List)
			subscriptions.GET("/active", h.Subscription.GetActive)
			subscriptions.GET("/progress", h.Subscription.GetProgress)
			subscriptions.GET("/summary", h.Subscription.GetSummary)
		}

		// 渠道监控（用户只读）
		monitors := authenticated.Group("/channel-monitors")
		{
			monitors.GET("", h.ChannelMonitor.List)
			monitors.GET("/:id/status", h.ChannelMonitor.GetStatus)
		}

		// V2 passive views require feature on + mode=v2.
		monitorV2 := authenticated.Group("/channel-monitor-v2")
		monitorV2.Use(panelRateLimiter.Heavy())
		monitorV2.Use(channelMonitorModeV2Guard(settingService))
		{
			monitorV2.GET("/dimensions", h.ChannelMonitorV2.Dimensions)
			monitorV2.GET("/snapshot", h.ChannelMonitorV2.Snapshot)
			monitorV2.GET("/models", h.ChannelMonitorV2.Models)
			monitorV2.GET("/matrix", h.ChannelMonitorV2.Matrix)
			monitorV2.GET("/errors", h.ChannelMonitorV2.Errors)
			monitorV2.GET("/users", h.ChannelMonitorV2.Users)
		}
	}
}

func smsFeatureGuard(svc interface{ Enabled(context.Context) bool }) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !svc.Enabled(c.Request.Context()) {
			response.ErrorWithDetails(c, 404, "SMS Verification is unavailable", "FEATURE_DISABLED", nil)
			c.Abort()
			return
		}
		c.Next()
	}
}

func emailFeatureGuard(svc interface{ Enabled(context.Context) bool }) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !svc.Enabled(c.Request.Context()) {
			response.ErrorWithDetails(c, 404, "Email service is unavailable", "FEATURE_DISABLED", nil)
			c.Abort()
			return
		}
		c.Next()
	}
}
