package service

import (
	"context"
	"errors"
	"math"
	"strings"

	"github.com/google/uuid"
)

const DurableUsageEventVersion = 1

var ErrInvalidDurableUsageEvent = errors.New("invalid durable usage settlement event")

// DurableUsageEvent freezes priced accounting inputs, not a request closure.
// No credentials, provider response bodies or mutable price lookup inputs.
// Usage is the existing usage-log projection; loaded relations are stripped.
type DurableUsageEvent struct {
	Version       int
	Command       UsageBillingCommand
	Usage         UsageLog
	NotifyBalance bool
}

// Validate checks the supported initial scope: a known, positive balance
// charge backed by a strict hold. Zero-cost pricing fallbacks cannot free it.
func (e DurableUsageEvent) Validate() error {
	c, u := e.Command, e.Usage
	id, err := uuid.Parse(c.BalanceReservationID)
	if c.ReviewHold != nil || e.Version != DurableUsageEventVersion || err != nil || id == uuid.Nil || id.String() != c.BalanceReservationID ||
		c.UserID <= 0 || c.APIKeyID <= 0 || c.AccountID <= 0 ||
		c.RequestID == "" || len(c.RequestID) > 255 || c.RequestID != strings.TrimSpace(c.RequestID) ||
		len(c.RequestFingerprint) != 64 ||
		c.UserID != u.UserID || c.APIKeyID != u.APIKeyID || c.AccountID != u.AccountID || c.RequestID != u.RequestID ||
		c.SubscriptionID != nil || c.SubscriptionCost != 0 || c.APIKeyQuotaCost != 0 || c.APIKeyRateLimitCost != 0 ||
		c.AccountQuotaCost != 0 || c.DeferredVideoSettlement ||
		u.SubscriptionID != nil || u.CreatedAt.IsZero() || u.User != nil || u.APIKey != nil || u.Account != nil || u.Group != nil || u.Subscription != nil ||
		u.ImageCount != 0 || u.VideoCount != 0 || u.OpenAIWSMode ||
		!validCost(u.ActualCost) || !validCost(c.BalanceCost) || math.IsNaN(u.TotalCost) || math.IsInf(u.TotalCost, 0) ||
		c.ExpectedUsageCost == nil || *c.ExpectedUsageCost != c.BalanceCost || QuantizeUsageBillingAmount(u.ActualCost) != c.BalanceCost {
		return ErrInvalidDurableUsageEvent
	}
	return nil
}

type DurableUsageReceipt struct {
	Command       UsageBillingCommand
	Result        UsageBillingApplyResult
	NotifyBalance bool
}

type DurableUsageBatchResult struct {
	Processed   int
	Quarantined int
	Busy        bool
	Applied     []DurableUsageReceipt
}

// Returned by the writer only for a transient failure before COMMIT was
// issued. A failed COMMIT acknowledgement must never carry this marker.
var ErrDurableUsageAppendBeforeCommit = errors.New("durable usage append interrupted before commit")

type DurableUsageSettlementStore interface {
	EnqueueDurableUsageBatch(context.Context, []DurableUsageEvent) ([]error, error)
	SettleDurableUsageBatch(context.Context, int) (DurableUsageBatchResult, error)
	OldestPendingDurableUsageSeconds(context.Context) (float64, error)
}

// tryCaptureDurableUsage returns handled=true for the canary path even when
// the journal did not acknowledge the write. Falling back to an in-memory
// apply or emitting a zero-cost placeholder then can contradict the durable
// event if its commit actually reached PostgreSQL.
func tryCaptureDurableUsage(ctx context.Context, usage *UsageLog, p *postUsageBillingParams, deps *billingDeps) (handled bool, err error) {
	if !DurableUsageCaptureRequested(ctx) || deps == nil || deps.billingCacheService == nil ||
		p == nil || p.User == nil || p.APIKey == nil || p.Account == nil || p.Cost == nil || usage == nil ||
		p.IsSubscriptionBill || p.SimpleModeKeyRateLimitOnly || p.DeferredVideoSettlement || p.APIKey.Quota > 0 || p.APIKey.HasRateLimits() ||
		p.shouldUpdateAccountQuota() || usage.OpenAIWSMode || usage.ImageCount > 0 || usage.VideoCount > 0 ||
		usage.TotalTokens() <= 0 || !validCost(p.Cost.ActualCost) {
		return false, nil
	}
	holdID := usageBalanceReservationID(ctx)
	if holdID == "" {
		return false, nil
	}
	if deps.userPlatformQuotaRepo != nil && p.Platform != "" && !deps.billingCacheService.journalConfirmsNoPlatformLimit(ctx, p.User.ID, p.Platform) {
		// The canary cannot move the platform quota window/Redis flusher onto
		// a second write path. Unknown policy keeps the original billing path.
		return false, nil
	}
	cmd := buildUsageBillingCommand(usage.RequestID, usage, p)
	if cmd == nil || cmd.BalanceCost <= 0 {
		return false, nil
	}
	cmd.BalanceReservationID = holdID
	u := *usage
	u.ActualCost = cmd.BalanceCost // exact committed scale; do not double-round NUMERIC(20,10)
	u.User, u.APIKey, u.Account, u.Group, u.Subscription = nil, nil, nil, nil, nil
	event := DurableUsageEvent{Version: DurableUsageEventVersion, Command: *cmd, Usage: u, NotifyBalance: p.User.BalanceNotifyEnabled}
	r := deps.billingCacheService.durableUsage
	if r == nil {
		return true, ErrBillingServiceUnavailable
	}
	// A caller disconnect after reported usage must not drop a payable job.
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), usageSettlementCaptureWait)
	defer cancel()
	if err := r.capture(writeCtx, event); err != nil {
		durableUsageMetrics.captureErrors.Add(1)
		return true, err
	}
	durableUsageMetrics.queued.Add(1)
	confirmHoldPersistence(ctx, holdID)
	confirmDurableUsageCompletion(ctx)
	return true, nil
}

// Reuse only a current, successful quota lookup. A legacy entry, cache miss,
// or read failure must not move a platform-quota charge off the old path.
func (s *BillingCacheService) journalConfirmsNoPlatformLimit(ctx context.Context, userID int64, platform string) bool {
	if s.cache == nil {
		return false
	}
	entry, hit, err := s.cache.GetUserPlatformQuotaCache(ctx, userID, platform)
	return err == nil && hit && entry != nil && entry.SchemaVersion == UserPlatformQuotaCacheSchemaV1 &&
		entry.DailyLimitUSD == nil && entry.WeeklyLimitUSD == nil && entry.MonthlyLimitUSD == nil
}
