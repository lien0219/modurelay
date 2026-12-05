package routes

import (
	"strconv"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/middleware"
	servermiddleware "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

func RegisterSupportChatRoutes(v1 *gin.RouterGroup, h *handler.SupportChatHandler, jwtAuth servermiddleware.JWTAuthMiddleware, settings *service.SettingService, redisClient redis.UniversalClient) {
	if h == nil {
		return
	}
	chat := v1.Group("/support-chat", handler.SupportChatPrivateRequest, servermiddleware.BackendModeUserGuard(settings))
	limiter := middleware.NewRateLimiter(redisClient)
	opts := middleware.RateLimitOptions{FailureMode: middleware.RateLimitFailClose, IPv6PrefixBits: 64}
	// A generous IP ceiling protects unauthenticated work; normal quotas belong
	// to verified accounts or visitor credentials, including across devices/IPs.
	ip := func(key string, limit int) gin.HandlerFunc {
		return limiter.LimitWithOptions("support-chat-ip-"+key, limit*10, time.Minute, opts)
	}
	guest := func(key string, limit int) gin.HandlerFunc {
		return supportChatIdentityLimit(limiter, key, limit, false)
	}
	accountLimit := func(key string, limit int) gin.HandlerFunc {
		return supportChatIdentityLimit(limiter, key, limit, true)
	}
	chat.GET("", ip("read", 240), guest("read", 240), h.GetVisitor)
	chat.GET("/availability", ip("availability", 180), guest("availability", 180), h.GetAvailability)
	chat.POST("/session", ip("session", 20), guest("session", 20), h.StartVisitorSession)
	chat.POST("/messages", ip("send", 40), guest("send", 40), h.SendVisitor)
	if jwtAuth == nil {
		return
	}
	jwt := gin.HandlerFunc(jwtAuth)
	account := chat.Group("/account")
	account.GET("", ip("read", 240), jwt, accountLimit("read", 240), h.GetAccount)
	account.POST("/session", ip("session", 20), jwt, accountLimit("session", 20), h.StartAccountSession)
	account.POST("/messages", ip("send", 40), jwt, accountLimit("send", 40), h.SendAccount)
}

func supportChatIdentityLimit(limiter *middleware.RateLimiter, operation string, limit int, account bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		identity := "guest:" + handler.SupportChatVisitorRateKey(c)
		if account {
			subject, ok := servermiddleware.GetAuthSubjectFromContext(c)
			if !ok || subject.UserID <= 0 {
				c.AbortWithStatus(401)
				return
			}
			identity = "account:" + strconv.FormatInt(subject.UserID, 10)
		} else if identity == "guest:" {
			// Before the first cookie exists, the IP ceiling still applies.
			c.Next()
			return
		}
		result, err := limiter.Allow(c.Request.Context(), "support-chat-identity:"+operation+":"+identity, limit, time.Minute)
		if err != nil || !result.Allowed {
			retry := result.RetryAfter
			if retry <= 0 {
				retry = time.Minute
			}
			c.Header("Retry-After", strconv.FormatInt(int64((retry+time.Second-1)/time.Second), 10))
			c.AbortWithStatusJSON(429, gin.H{"message": "Too many requests, please try again later"})
			return
		}
		c.Next()
	}
}

func registerAdminSupportChatRoutes(admin *gin.RouterGroup, h *handler.SupportChatHandler) {
	if h == nil {
		return
	}
	chat := admin.Group("/support-chat", handler.SupportChatPrivateRequest)
	chat.GET("", h.ListAdmin)
	chat.GET("/unread-count", h.UnreadCountAdmin)
	chat.GET("/assignees", h.ListAssignees)
	chat.POST("/availability", h.SetAvailability)
	chat.GET("/:id", h.GetAdmin)
	chat.POST("/:id/assignment", h.ChangeAssignment)
	chat.POST("/:id/messages", h.SendAdmin)
	chat.POST("/:id/read", h.ReadAdmin)
	chat.POST("/:id/close", h.CloseAdmin)
}
