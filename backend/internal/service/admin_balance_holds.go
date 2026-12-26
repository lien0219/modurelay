package service

import (
	"context"
	"encoding/json"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// HoldDiagnosis contains only display-safe evidence, never request bodies,
// client correlation keys or billing fingerprints. Empty amounts are unknown.
type HoldDiagnosis struct {
	WireStatus       int    `json:"wire_status,omitempty"`
	Reason           string `json:"reason,omitempty"`
	Model            string `json:"model,omitempty"`
	Route            string `json:"route,omitempty"`
	Source           string `json:"source,omitempty"`
	UsageCost        string `json:"usage_cost,omitempty"`
	BalanceCost      string `json:"balance_cost,omitempty"`
	SubscriptionCost string `json:"subscription_cost,omitempty"`
	IntentState      string `json:"intent_state,omitempty"`
	UpstreamStatus   int    `json:"upstream_status,omitempty"`
	Barrier          string `json:"barrier,omitempty"`
}

// BalanceHoldReview is a diagnostic projection, NOT proof of non-consumption.
// No prompts, credentials, raw upstream bodies or user identity fields.
type BalanceHoldReview struct {
	Diagnosis         *HoldDiagnosis `json:"diagnosis,omitempty"`
	ExceptionKind     string         `json:"exception_kind,omitempty"`
	ExceptionSnapshot string         `json:"exception_snapshot,omitempty"`
	// Only for a failed hold that cannot be released as proven non-consumption.
	// This is never a valid snapshot for the evidence review endpoints.
	WaiverSnapshot   string          `json:"waiver_snapshot,omitempty"`
	ConflictReason   string          `json:"conflict_reason,omitempty"`
	ReviewSnapshot   string          `json:"review_snapshot,omitempty"`
	ProviderCheck    string          `json:"provider_check,omitempty"`
	ReservationID    string          `json:"reservation_id"`
	GatewayRequestID string          `json:"gateway_request_id"`
	AmountUSD        string          `json:"amount_usd"`
	CreatedAt        *time.Time      `json:"created_at,omitempty"`
	ExpiresAt        *time.Time      `json:"expires_at,omitempty"`
	Reviewable       bool            `json:"reviewable"`
	ReservedTotal    string          `json:"reserved_total"`
	Balance          string          `json:"balance"`
	Available        string          `json:"available"`
	ErrorID          int64           `json:"error_id"`
	APIKeyID         int64           `json:"api_key_id"`
	Path             string          `json:"path"`
	Status           int             `json:"status"`
	Attempts         json.RawMessage `json:"attempts"`
	Disposition      string          `json:"disposition"`
}

// PostgreSQL amounts use a single snapshot. Redis hints are an estimate, not
// a second deduction. The difference can be negative after a separate debit.
type BalanceReservationSummary struct {
	RecentUSD    string `json:"recent_usd,omitempty"`
	AgedUSD      string `json:"aged_usd,omitempty"`
	Inconsistent bool   `json:"inconsistent,omitempty"`
	Mode         string `json:"mode"`
	Balance      string `json:"balance"`
	Reserved     string `json:"reserved"`
	Available    string `json:"available"`
	Count        int64  `json:"count"`
	OlderThan2h  int64  `json:"older_than_2h"`
}

type BalanceHoldPage struct {
	WaiverID      string              `json:"waiver_id,omitempty"`
	WaiverHistory bool                `json:"waiver_history,omitempty"`
	Mode          string              `json:"mode"`
	Items         []BalanceHoldReview `json:"items"`
	More          bool                `json:"more"`
	Count         int64               `json:"count"`
	Reserved      string              `json:"reserved"`
}

type HoldAlertQuery struct {
	Offset        int
	UserID        int64
	IncludeRecent bool
}

type HoldAlert struct {
	TotalUsers   int64      `json:"-"`
	AgedCount    int64      `json:"aged_count"`
	Inconsistent bool       `json:"inconsistent,omitempty"`
	UserID       int64      `json:"user_id"`
	Count        int64      `json:"count"`
	Amount       string     `json:"amount"`
	Oldest       *time.Time `json:"oldest"`
	Available    string     `json:"available"`
}

type BalanceHoldApproval struct {
	Snapshot         string `json:"snapshot"`
	ErrorID          int64  `json:"error_id"`
	GatewayRequestID string `json:"gateway_request_id"`
	AmountUSD        string `json:"amount_usd"`
	Kind             string `json:"kind"`
	Reference        string `json:"reference"`
	ConfirmDrained   bool   `json:"confirm_drained"`
}

type AdminBalanceHolds interface {
	balanceHoldActions
	BalanceHoldDetails(context.Context, int64, int, bool) (*BalanceHoldPage, error)
}

type balanceHoldActions interface {
	BalanceHoldAlerts(context.Context, HoldAlertQuery) ([]HoldAlert, error)
	ApproveBalanceHold(context.Context, int64, uuid.UUID, int64, BalanceHoldApproval) error
}

type balanceHoldStore interface {
	balanceHoldActions
	BalanceHoldDetails(context.Context, int64, int) (*BalanceHoldPage, error)
}

type redisHoldReader interface {
	ReadInflightHolds(context.Context, int64, int, int) (*BalanceHoldPage, error)
}

func (s *adminServiceImpl) holdMode() string {
	if s.cfg == nil || s.cfg.RunMode == config.RunModeSimple || !s.cfg.Billing.InflightReservation.Enabled {
		return "disabled"
	}
	if s.cfg.Billing.InflightReservation.UsesDurableBalance() {
		return "postgres"
	}
	return "redis"
}

func (s *adminServiceImpl) redisHolds(ctx context.Context, userID int64, offset, limit int) (*BalanceHoldPage, error) {
	if s.billingCacheService == nil {
		return nil, ErrBillingServiceUnavailable
	}
	reader, ok := s.billingCacheService.cache.(redisHoldReader)
	if !ok {
		return nil, ErrBillingServiceUnavailable
	}
	return reader.ReadInflightHolds(ctx, userID, offset, limit)
}

func (s *adminServiceImpl) GetBalanceReservationSummary(ctx context.Context, userID int64) (*BalanceReservationSummary, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	mode := s.holdMode()
	if mode == "postgres" {
		reader, ok := s.userRepo.(interface {
			GetBalanceReservationSummary(context.Context, int64) (*BalanceReservationSummary, error)
		})
		if !ok {
			return nil, ErrBillingServiceUnavailable
		}
		summary, err := reader.GetBalanceReservationSummary(ctx, userID)
		if err != nil {
			return nil, err
		}
		summary.Mode = mode
		return summary, nil
	}
	reader, ok := s.userRepo.(interface {
		WalletBalanceText(context.Context, int64) (string, error)
	})
	if !ok {
		return nil, ErrBillingServiceUnavailable
	}
	raw, err := reader.WalletBalanceText(ctx, userID)
	if err != nil {
		return nil, err
	}
	balance, err := decimal.NewFromString(raw)
	if err != nil {
		return nil, err
	}
	summary := &BalanceReservationSummary{Balance: raw, Mode: mode, Reserved: "0.00000000", Available: raw}
	if mode == "redis" {
		hints, err := s.redisHolds(ctx, userID, 0, 0)
		if err != nil {
			return nil, err
		}
		reserved, err := decimal.NewFromString(hints.Reserved)
		if err != nil {
			return nil, err
		}
		summary.Reserved = hints.Reserved
		summary.Count = hints.Count
		summary.Available = balance.Sub(reserved).StringFixed(8)
	}
	return summary, nil
}

func (s *adminServiceImpl) BalanceHoldAlerts(ctx context.Context, query HoldAlertQuery) ([]HoldAlert, error) {
	store, ok := s.userRepo.(balanceHoldStore)
	if !ok {
		return nil, ErrBillingServiceUnavailable
	}
	return store.BalanceHoldAlerts(ctx, query)
}

func (s *adminServiceImpl) BalanceHoldDetails(ctx context.Context, uid int64, offset int, historical bool) (*BalanceHoldPage, error) {
	if !historical && s.holdMode() == "redis" {
		return s.redisHolds(ctx, uid, offset, 20)
	}
	if !historical && s.holdMode() == "disabled" {
		return &BalanceHoldPage{Mode: "disabled", Items: []BalanceHoldReview{}}, nil
	}
	store, ok := s.userRepo.(balanceHoldStore)
	if !ok {
		return nil, ErrBillingServiceUnavailable
	}
	page, err := store.BalanceHoldDetails(ctx, uid, offset)
	if err == nil && s.holdMode() != "postgres" {
		for i := range page.Items {
			page.Items[i].Reviewable = false
			page.Items[i].ReviewSnapshot = ""
			page.Items[i].WaiverSnapshot = ""
			page.Items[i].ExceptionSnapshot = ""
		}
	}
	return page, err
}

func (s *adminServiceImpl) ApproveBalanceHold(ctx context.Context, uid int64, id uuid.UUID, actor int64, input BalanceHoldApproval) error {
	store, ok := s.userRepo.(balanceHoldStore)
	if !ok || s.holdMode() != "postgres" || actor <= 0 || uid <= 0 || !input.ConfirmDrained || id == uuid.Nil {
		return infraerrors.Forbidden("HOLD_REVIEW_FORBIDDEN", "Hold cannot be reviewed by this operator")
	}
	return store.ApproveBalanceHold(ctx, uid, id, actor, input)
}
