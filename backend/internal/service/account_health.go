package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net"
	"net/http"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/Wei-Shaw/sub2api/internal/config"
)

type AccountHealthState string

const (
	AccountHealthStateWarming  AccountHealthState = "warming"
	AccountHealthStateHealthy  AccountHealthState = "healthy"
	AccountHealthStateDegraded AccountHealthState = "degraded"
	AccountHealthStateOpen     AccountHealthState = "open"
	AccountHealthStateHalfOpen AccountHealthState = "half_open"
)

type AccountHealthEvent struct {
	AccountID     int64
	Success       bool
	LatencyMs     int64
	FailureReason string
}

type AccountHealthSnapshot struct {
	Score               float64            `json:"score"`
	State               AccountHealthState `json:"state"`
	SampleCount         int64              `json:"sample_count"`
	ErrorRateEWMA       float64            `json:"error_rate_ewma"`
	LatencyEWMAMs       float64            `json:"latency_ewma_ms"`
	ConsecutiveFailures int                `json:"consecutive_failures"`
	OpenCount           int                `json:"open_count"`
	OpenUntilUnix       int64              `json:"open_until_unix,omitempty"`
	LastFailureReason   string             `json:"last_failure_reason,omitempty"`
	LastFailureAtUnix   int64              `json:"last_failure_at_unix,omitempty"`
	LastSuccessAtUnix   int64              `json:"last_success_at_unix,omitempty"`
	WindowSampleCount   int64              `json:"window_sample_count"`
	WindowFailureCount  int64              `json:"window_failure_count"`
	WindowErrorRate     float64            `json:"window_error_rate"`
	WindowStartedAtUnix int64              `json:"window_started_at_unix"`
	UpdatedAtUnix       int64              `json:"updated_at_unix"`
}

type AccountHealthPolicy struct {
	MinimumSamples      int
	DegradedScore       float64
	OpenScore           float64
	ConsecutiveFailures int
	BaseCooldown        time.Duration
	MaxCooldown         time.Duration
	HalfOpenMaxProbes   int
	StateTTL            time.Duration
	LocalCacheTTL       time.Duration
}

type AccountHealthCache interface {
	Record(ctx context.Context, event AccountHealthEvent, policy AccountHealthPolicy) (*AccountHealthSnapshot, error)
	GetBatch(ctx context.Context, accountIDs []int64) (map[int64]*AccountHealthSnapshot, error)
	AcquireProbe(ctx context.Context, accountID int64, limit int, ttl time.Duration) (token string, acquired bool, err error)
	ReleaseProbe(ctx context.Context, accountID int64, token string) error
}

// AccountHealthResetter is an optional administrative extension. Keeping it
// separate avoids forcing test and alternative health-cache backends to reset.
type AccountHealthResetter interface {
	ResetHealth(ctx context.Context, accountID int64, ttl time.Duration) (*AccountHealthSnapshot, error)
}

// Short-lived switch cache prevents one database read per health event at
// high QPS. A local admin edit explicitly invalidates its entry; other
// instances observe the change within the small TTL.
type accountHealthEnabledEntry struct {
	enabled   bool
	expiresAt time.Time
}

var accountHealthEnabledSF singleflight.Group

const accountHealthEnabledCacheTTL = time.Second

// InvalidateAccountHealthEnabled immediately drops this instance's cached switch.
func (s *RateLimitService) InvalidateAccountHealthEnabled(accountID int64) {
	if s != nil {
		s.accountHealthEnabledLocal.Delete(accountID)
	}
}

func (s *RateLimitService) accountHealthEnabled(ctx context.Context, accountID int64) bool {
	if s == nil || accountID <= 0 {
		return false
	}
	if item, ok := s.accountHealthEnabledLocal.Load(accountID); ok {
		if entry, ok := item.(accountHealthEnabledEntry); ok && time.Now().Before(entry.expiresAt) {
			return entry.enabled
		}
	}
	if s.accountRepo == nil {
		// Test-only and uninitialized services retain their previous behavior.
		return true
	}
	key := fmt.Sprintf("%p:%d", s, accountID)
	value, err, _ := accountHealthEnabledSF.Do(key, func() (any, error) {
		account, err := s.accountRepo.GetByID(ctx, accountID)
		if err != nil || account == nil {
			return false, err
		}
		enabled := account.HealthScoreEnabled()
		s.accountHealthEnabledLocal.Store(accountID, accountHealthEnabledEntry{
			enabled:   enabled,
			expiresAt: time.Now().Add(accountHealthEnabledCacheTTL),
		})
		return enabled, nil
	})
	if err != nil {
		slog.Warn("account_health_switch_lookup_failed", "account_id", accountID, "error", err)
		return false // do not record samples when the switch cannot be verified
	}
	enabled, _ := value.(bool)
	return enabled
}

type accountHealthLocalEntry struct {
	snapshot  *AccountHealthSnapshot
	expiresAt time.Time
}

func accountHealthPolicyFromConfig(cfg *config.Config) (AccountHealthPolicy, bool, bool) {
	if cfg == nil || !cfg.Gateway.AccountHealth.Enabled {
		return AccountHealthPolicy{}, false, false
	}
	health := cfg.Gateway.AccountHealth
	policy := AccountHealthPolicy{
		MinimumSamples:      health.MinimumSamples,
		DegradedScore:       health.DegradedScore,
		OpenScore:           health.OpenScore,
		ConsecutiveFailures: health.ConsecutiveFailures,
		BaseCooldown:        time.Duration(health.BaseCooldownSeconds) * time.Second,
		MaxCooldown:         time.Duration(health.MaxCooldownSeconds) * time.Second,
		HalfOpenMaxProbes:   health.HalfOpenMaxProbes,
		StateTTL:            time.Duration(health.StateTTLSeconds) * time.Second,
		LocalCacheTTL:       time.Duration(health.LocalCacheTTLMS) * time.Millisecond,
	}
	if policy.MinimumSamples < 1 {
		policy.MinimumSamples = 10
	}
	if policy.DegradedScore <= 0 || policy.DegradedScore > 100 {
		policy.DegradedScore = 80
	}
	if policy.OpenScore <= 0 || policy.OpenScore >= policy.DegradedScore {
		policy.OpenScore = 45
	}
	if policy.ConsecutiveFailures < 1 {
		policy.ConsecutiveFailures = 3
	}
	if policy.BaseCooldown <= 0 {
		policy.BaseCooldown = 30 * time.Second
	}
	if policy.MaxCooldown < policy.BaseCooldown {
		policy.MaxCooldown = policy.BaseCooldown
		if policy.MaxCooldown < 10*time.Minute {
			policy.MaxCooldown = 10 * time.Minute
		}
	}
	if policy.HalfOpenMaxProbes < 1 {
		policy.HalfOpenMaxProbes = 1
	}
	if policy.StateTTL <= 0 {
		policy.StateTTL = 24 * time.Hour
	}
	if policy.LocalCacheTTL <= 0 {
		policy.LocalCacheTTL = 500 * time.Millisecond
	}
	return policy, true, health.EnforcementEnabled
}

func defaultAccountHealthSnapshot() *AccountHealthSnapshot {
	return &AccountHealthSnapshot{Score: 100, State: AccountHealthStateWarming}
}

func normalizeAccountHealthSnapshot(snapshot *AccountHealthSnapshot, now time.Time) *AccountHealthSnapshot {
	if snapshot == nil {
		return defaultAccountHealthSnapshot()
	}
	copy := *snapshot
	copy.Score = math.Max(0, math.Min(100, copy.Score))
	// Old Redis snapshots may carry a cooling-until timestamp. In the new
	// advisory scoring model it is diagnostic only, never an eligibility gate.
	if copy.State == "" {
		copy.State = AccountHealthStateWarming
	}
	return &copy
}

func cloneAccountHealthSnapshot(snapshot *AccountHealthSnapshot) *AccountHealthSnapshot {
	if snapshot == nil {
		return nil
	}
	copy := *snapshot
	return &copy
}

func (s *RateLimitService) SetAccountHealthCache(cache AccountHealthCache) {
	if s == nil {
		return
	}
	s.accountHealthCache = cache
}

func (s *RateLimitService) accountHealthPolicy() (AccountHealthPolicy, bool, bool) {
	if s == nil || s.accountHealthCache == nil {
		return AccountHealthPolicy{}, false, false
	}
	return accountHealthPolicyFromConfig(s.cfg)
}

func (s *RateLimitService) GetAccountHealthSnapshots(ctx context.Context, accountIDs []int64) map[int64]*AccountHealthSnapshot {
	policy, enabled, _ := s.accountHealthPolicy()
	if !enabled || len(accountIDs) == 0 {
		return nil
	}

	now := time.Now()
	result := make(map[int64]*AccountHealthSnapshot, len(accountIDs))
	missing := make([]int64, 0, len(accountIDs))
	seen := make(map[int64]struct{}, len(accountIDs))
	for _, accountID := range accountIDs {
		if accountID <= 0 {
			continue
		}
		if _, ok := seen[accountID]; ok {
			continue
		}
		seen[accountID] = struct{}{}
		if cached, ok := s.accountHealthLocal.Load(accountID); ok {
			entry, valid := cached.(accountHealthLocalEntry)
			if valid && now.Before(entry.expiresAt) {
				result[accountID] = normalizeAccountHealthSnapshot(entry.snapshot, now)
				continue
			}
			s.accountHealthLocal.Delete(accountID)
		}
		missing = append(missing, accountID)
	}

	if len(missing) > 0 {
		fetched, err := s.accountHealthCache.GetBatch(ctx, missing)
		if err != nil {
			slog.Warn("account_health_batch_read_failed", "count", len(missing), "error", err)
		} else {
			for _, accountID := range missing {
				snapshot := normalizeAccountHealthSnapshot(fetched[accountID], now)
				result[accountID] = snapshot
				s.accountHealthLocal.Store(accountID, accountHealthLocalEntry{
					snapshot:  cloneAccountHealthSnapshot(snapshot),
					expiresAt: now.Add(policy.LocalCacheTTL),
				})
			}
		}
	}

	return result
}

// ResetAccountHealth manually restarts health sampling for an existing account.
// It never clears hard scheduling guards (disabled, quota, rate limit, etc.).
func (s *RateLimitService) ResetAccountHealth(ctx context.Context, accountID int64) (*AccountHealthSnapshot, error) {
	if accountID <= 0 {
		return nil, fmt.Errorf("invalid account ID")
	}
	policy, enabled, _ := s.accountHealthPolicy()
	if !enabled {
		return nil, fmt.Errorf("account health tracking is disabled")
	}
	resetter, ok := s.accountHealthCache.(AccountHealthResetter)
	if !ok {
		return nil, fmt.Errorf("account health reset is unavailable")
	}
	snapshot, err := resetter.ResetHealth(ctx, accountID, policy.StateTTL)
	if err != nil {
		return nil, err
	}
	// Drop the local snapshot immediately. Other instances have at most the
	// configured short local TTL before observing the reset Redis state.
	s.accountHealthLocal.Delete(accountID)
	return snapshot, nil
}

func (s *RateLimitService) recordAccountHealth(ctx context.Context, event AccountHealthEvent) {
	policy, enabled, _ := s.accountHealthPolicy()
	if !enabled || event.AccountID <= 0 || !s.accountHealthEnabled(ctx, event.AccountID) {
		return
	}
	if len(event.FailureReason) > 256 {
		event.FailureReason = event.FailureReason[:256]
	}
	snapshot, err := s.accountHealthCache.Record(ctx, event, policy)
	if err != nil {
		slog.Warn("account_health_record_failed", "account_id", event.AccountID, "success", event.Success, "error", err)
		return
	}
	if snapshot != nil {
		s.accountHealthLocal.Store(event.AccountID, accountHealthLocalEntry{
			snapshot:  normalizeAccountHealthSnapshot(snapshot, time.Now()),
			expiresAt: time.Now().Add(policy.LocalCacheTTL),
		})
	}
}

func (s *RateLimitService) ObserveAccountHealthSuccess(ctx context.Context, account *Account, latency time.Duration) {
	if account == nil {
		return
	}
	latencyMs := latency.Milliseconds()
	if latencyMs < 0 {
		latencyMs = 0
	}
	s.recordAccountHealth(ctx, AccountHealthEvent{
		AccountID: account.ID,
		Success:   true,
		LatencyMs: latencyMs,
	})
}

func (s *RateLimitService) ObserveAccountHealthFailure(ctx context.Context, accountID int64, observedErr error) {
	if accountID <= 0 || !shouldPenalizeAccountHealth(ctx, observedErr) {
		return
	}
	s.recordAccountHealth(ctx, AccountHealthEvent{
		AccountID:     accountID,
		FailureReason: accountHealthFailureReason(observedErr),
	})
}

func shouldPenalizeAccountHealth(ctx context.Context, observedErr error) bool {
	if observedErr == nil || (ctx != nil && ctx.Err() != nil) || errors.Is(observedErr, context.Canceled) {
		return false
	}
	var failoverErr *UpstreamFailoverError
	if !errors.As(observedErr, &failoverErr) {
		return true
	}
	if failoverErr.RequestScopedTransient || failoverErr.Scope == GatewayFailureScopeProvider || failoverErr.Scope == GatewayFailureScopeRequest {
		return false
	}
	if failoverErr.StatusCode == http.StatusTooManyRequests {
		return false
	}
	if failoverErr.StatusCode >= 400 && failoverErr.StatusCode < 500 && failoverErr.StatusCode != http.StatusUnauthorized && failoverErr.StatusCode != http.StatusForbidden {
		return false
	}
	return failoverErr.ShouldReportAccountScheduleFailure()
}

func accountHealthFailureReason(observedErr error) string {
	var failoverErr *UpstreamFailoverError
	if errors.As(observedErr, &failoverErr) {
		if failoverErr.Reason != "" {
			return string(failoverErr.Reason)
		}
		if failoverErr.StatusCode > 0 {
			return fmt.Sprintf("upstream_http_%d", failoverErr.StatusCode)
		}
	}
	if errors.Is(observedErr, context.DeadlineExceeded) {
		return "upstream_timeout"
	}
	var netErr net.Error
	if errors.As(observedErr, &netErr) && netErr.Timeout() {
		return "upstream_timeout"
	}
	return "upstream_failure"
}

// Health scoring is advisory. It may reorder eligible accounts but never
// changes their eligibility, disables a group, or creates per-request probes.
func (s *RateLimitService) annotateAccountsWithHealth(ctx context.Context, accounts []Account) []Account {
	_, enabled, rankByHealth := s.accountHealthPolicy()
	if !enabled || len(accounts) == 0 {
		return accounts
	}
	ids := make([]int64, 0, len(accounts))
	for i := range accounts {
		ids = append(ids, accounts[i].ID)
	}
	snapshots := s.GetAccountHealthSnapshots(ctx, ids)
	if len(snapshots) == 0 {
		return accounts
	}
	// Always retain every input candidate. Manual pause, quota, model,
	// channel, and rate-limit checks are applied independently upstream.
	annotated := make([]Account, len(accounts))
	copy(annotated, accounts)
	for i := range annotated {
		if !annotated[i].HealthScoreEnabled() {
			// Disabled accounts have a neutral ranking and are never excluded.
			annotated[i].setSchedulingHealth(defaultAccountHealthSnapshot(), false)
			continue
		}
		snapshot := snapshots[annotated[i].ID]
		if snapshot == nil {
			snapshot = defaultAccountHealthSnapshot()
		}
		annotated[i].setSchedulingHealth(snapshot, rankByHealth)
	}
	return annotated
}

// Preserve the gateway's slot-acquisition interface, but health no longer
// blocks waiting or probes. Existing hard concurrency limits remain active.
func (s *RateLimitService) accountHealthAllowsWait(_ *Account) bool {
	return true
}

func (s *RateLimitService) acquireAccountHealthProbe(_ context.Context, _ *Account) (string, bool) {
	return "", true
}

func (s *RateLimitService) releaseAccountHealthProbe(_ context.Context, _ int64, _ string) {}

func (a *Account) setSchedulingHealth(snapshot *AccountHealthSnapshot, enforce bool) {
	if a == nil || snapshot == nil {
		return
	}
	a.schedulingHealthKnown = true
	a.schedulingHealthEnforced = enforce
	a.schedulingHealthScore = snapshot.Score
	a.schedulingHealthState = snapshot.State
}

func copySchedulingHealthAnnotation(source, target *Account) {
	if source == nil || target == nil || !source.schedulingHealthKnown {
		return
	}
	target.schedulingHealthKnown = source.schedulingHealthKnown
	target.schedulingHealthEnforced = source.schedulingHealthEnforced
	target.schedulingHealthScore = source.schedulingHealthScore
	target.schedulingHealthState = source.schedulingHealthState
}

func accountSchedulingHealthScore(account *Account) float64 {
	if account == nil || !account.schedulingHealthKnown || !account.schedulingHealthEnforced {
		return 100
	}
	return account.schedulingHealthScore
}

func compareAccountSchedulingHealth(left, right *Account) int {
	leftScore := accountSchedulingHealthScore(left)
	rightScore := accountSchedulingHealthScore(right)
	switch {
	case leftScore > rightScore:
		return -1
	case leftScore < rightScore:
		return 1
	default:
		return 0
	}
}
