package handler

import (
	"context"
	"strconv"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

func admitDurableUsageRequest(c *gin.Context, billing *service.BillingCacheService, key *service.APIKey,
	writeError func(*gin.Context, int, string, string)) (func(), bool) {
	switch GetInboundEndpoint(c) {
	case EndpointResponses, EndpointChatCompletions:
	default:
		return inflightNoop, true
	}
	ctx, done, err := billing.AdmitDurableUsage(c.Request.Context(), key)
	if err != nil {
		status, code, message, retryAfter := billingErrorDetails(err)
		if retryAfter > 0 {
			c.Header("Retry-After", strconv.Itoa(retryAfter))
		}
		writeError(c, status, code, message)
		return inflightNoop, false
	}
	ctx, shareQueueBudget := billing.WithAdaptiveAdmissionQueueBudget(ctx, key)
	if shareQueueBudget || service.DurableUsageCaptureRequested(ctx) {
		c.Request = c.Request.WithContext(ctx)
	}
	return done, true
}

// A ready financial event never waits in the process-local usage task queue.
// Do not hold gin.Context or respond again: the upstream stream may already
// have written output. The strict hold stays in place on an unconfirmed write.
func runDurableUsageCapture(parent context.Context, task service.UsageRecordTask) bool {
	if !service.DurableUsageCaptureRequested(parent) || !service.InflightReservationFromContext(parent).IsDurableBalance() {
		return false
	}
	task, _ = wrapUsageRecordTaskContext(parent, task)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	defer func() {
		if p := recover(); p != nil {
			logger.L().Error("durable usage capture panicked; reservation remains pending", zap.Any("panic", p))
		}
	}()
	task(ctx)
	return true
}
