package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

// ActivityAdminRecord is an event plus current, lifetime user/activity totals.
// BalanceAfter belongs to the event and may be absent on historical zero wins.
// Recharge amounts are gross credited balances; refunds do not rewrite history.
type ActivityAdminRecord struct {
	ID                      int64                   `json:"id"`
	Kind                    string                  `json:"kind"`
	ActivityID              int64                   `json:"activity_id"`
	ActivitySlug            string                  `json:"activity_slug"`
	ActivityTitle           string                  `json:"activity_title"`
	ConfigVersion           int                     `json:"config_version"`
	UserID                  int64                   `json:"user_id"`
	UserEmail               string                  `json:"user_email"`
	UserName                string                  `json:"user_name"`
	UserStatus              string                  `json:"user_status"`
	RewardAmount            string                  `json:"reward_amount"`
	BalanceBefore           *string                 `json:"balance_before"`
	BalanceAfter            *string                 `json:"balance_after"`
	CreatedAt               time.Time               `json:"created_at"`
	RequestID               string                  `json:"request_id"`
	PrizeName               string                  `json:"prize_name"`
	ClaimDay                *string                 `json:"claim_day"`
	CurrentBalance          string                  `json:"current_balance"`
	UserTotalRecharged      string                  `json:"user_total_recharged"`
	PlatformRechargeCount   int64                   `json:"platform_recharge_count"`
	PlatformRechargeAmount  string                  `json:"platform_recharge_amount"`
	RedeemRechargeCount     int64                   `json:"redeem_recharge_count"`
	RedeemRechargeAmount    string                  `json:"redeem_recharge_amount"`
	PlatformRechargePreview []ActivityAdminRecharge `json:"platform_recharge_preview"`
	RedeemRechargePreview   []ActivityAdminRecharge `json:"redeem_recharge_preview"`
	LotteryGrantedDraws     int                     `json:"lottery_granted_draws"`
	LotteryUsedDraws        int                     `json:"lottery_used_draws"`
	LotteryAvailableDraws   int                     `json:"lottery_available_draws"`
	LotteryRewardTotal      string                  `json:"lottery_reward_total"`
	BenefitClaimCount       int64                   `json:"benefit_claim_count"`
	BenefitRewardTotal      string                  `json:"benefit_reward_total"`
	BenefitClaimDays        int64                   `json:"benefit_claim_days"`
}

type ActivityAdminRecordFilter struct {
	Kind              string
	Page              int
	PageSize          int
	Search            string
	ActivityID        int64
	StartTime         *time.Time
	EndTime           *time.Time
	MinAmount         string
	MaxAmount         string
	RechargeSource    string
	UserStatus        string
	RewardResult      string
	MinTotalRecharged string
	MaxTotalRecharged string
	SortBy            string
	SortOrder         string
}

// ActivityAdminRecharge describes one credited balance transaction, without a
// usable redemption code or the payment provider's transaction identifier.
type ActivityAdminRecharge struct {
	ID          int64      `json:"id"`
	Source      string     `json:"source"`
	Amount      string     `json:"amount"`
	CreditedAt  *time.Time `json:"credited_at"`
	PaymentType string     `json:"payment_type"`
	OrderNo     string     `json:"order_no"`
}

type ActivityAdminRechargeFilter struct {
	Source   string
	Page     int
	PageSize int
}

type ActivityAdminRechargePage struct {
	Items    []ActivityAdminRecharge `json:"items"`
	Total    int64                   `json:"total"`
	Page     int                     `json:"page"`
	PageSize int                     `json:"page_size"`
}

type ActivityAdminRechargesRepository interface {
	ListAdminRecordRecharges(context.Context, string, int64, ActivityAdminRechargeFilter) (*ActivityAdminRechargePage, error)
}

type ActivityAdminRecordPage struct {
	Items    []ActivityAdminRecord `json:"items"`
	Total    int64                 `json:"total"`
	Page     int                   `json:"page"`
	PageSize int                   `json:"page_size"`
}

// Optional extension keeps existing non-admin repository consumers unchanged.
type ActivityAdminRecordsRepository interface {
	ListAdminRecords(context.Context, ActivityAdminRecordFilter, time.Time) (*ActivityAdminRecordPage, error)
	GetAdminRecord(context.Context, string, int64, time.Time) (*ActivityAdminRecord, error)
}

func (s *ActivityService) AdminRecords(ctx context.Context, filter ActivityAdminRecordFilter) (*ActivityAdminRecordPage, error) {
	if filter.Kind != "lottery" && filter.Kind != "benefit" {
		return nil, ErrActivityRequestInvalid
	}
	if filter.Page < 0 || filter.Page > 1_000_000 || filter.PageSize < 0 || filter.PageSize > 100 || filter.ActivityID < 0 {
		return nil, ErrActivityRequestInvalid
	}
	if filter.Page == 0 {
		filter.Page = 1
	}
	if filter.PageSize == 0 {
		filter.PageSize = 20
	}
	filter.Search = strings.TrimSpace(filter.Search)
	if len(filter.Search) > 200 || (filter.StartTime != nil && filter.EndTime != nil && !filter.StartTime.Before(*filter.EndTime)) {
		return nil, ErrActivityRequestInvalid
	}
	if filter.RechargeSource != "" && filter.RechargeSource != "platform" && filter.RechargeSource != "redeem" && filter.RechargeSource != "both" && filter.RechargeSource != "none" {
		return nil, ErrActivityRequestInvalid
	}
	if filter.UserStatus != "" && filter.UserStatus != "active" && filter.UserStatus != "disabled" {
		return nil, ErrActivityRequestInvalid
	}
	if filter.RewardResult != "" && filter.RewardResult != "won" && filter.RewardResult != "zero" {
		return nil, ErrActivityRequestInvalid
	}
	if filter.SortBy == "" {
		filter.SortBy = "created_at"
	}
	switch filter.SortBy {
	case "created_at", "reward_amount", "balance_before", "balance_after", "user_total_recharged", "current_balance", "user_id":
	default:
		return nil, ErrActivityRequestInvalid
	}
	if filter.SortOrder == "" {
		filter.SortOrder = "desc"
	}
	if filter.SortOrder != "asc" && filter.SortOrder != "desc" {
		return nil, ErrActivityRequestInvalid
	}
	if !validActivityRecordAmountRange(filter.MinAmount, filter.MaxAmount) || !validActivityRecordAmountRange(filter.MinTotalRecharged, filter.MaxTotalRecharged) {
		return nil, ErrActivityRequestInvalid
	}
	repo, ok := s.repo.(ActivityAdminRecordsRepository)
	if !ok {
		return nil, errors.New("activity admin record repository is unavailable")
	}
	return repo.ListAdminRecords(ctx, filter, time.Now().UTC())
}

func validActivityRecordAmountRange(minimum, maximum string) bool {
	var minAmount, maxAmount decimal.Decimal
	for index, value := range []string{minimum, maximum} {
		if value == "" {
			continue
		}
		if len(value) > 32 || strings.ContainsAny(value, "eE") {
			return false
		}
		amount, err := decimal.NewFromString(value)
		if err != nil || amount.IsNegative() || amount.GreaterThan(decimal.NewFromInt(1_000_000_000_000)) || !amount.Equal(amount.Truncate(8)) {
			return false
		}
		if index == 0 {
			minAmount = amount
		} else {
			maxAmount = amount
		}
	}
	return minimum == "" || maximum == "" || !minAmount.GreaterThan(maxAmount)
}

func (s *ActivityService) AdminRecordDetail(ctx context.Context, kind string, id int64) (*ActivityAdminRecord, error) {
	if (kind != "lottery" && kind != "benefit") || id <= 0 {
		return nil, ErrActivityRequestInvalid
	}
	repo, ok := s.repo.(ActivityAdminRecordsRepository)
	if !ok {
		return nil, errors.New("activity admin record repository is unavailable")
	}
	return repo.GetAdminRecord(ctx, kind, id, time.Now().UTC())
}

func (s *ActivityService) AdminRecordRecharges(ctx context.Context, kind string, id int64, filter ActivityAdminRechargeFilter) (*ActivityAdminRechargePage, error) {
	if (kind != "lottery" && kind != "benefit") || id <= 0 || (filter.Source != "platform" && filter.Source != "redeem") || filter.Page < 0 || filter.Page > 1_000_000 || filter.PageSize < 0 || filter.PageSize > 100 {
		return nil, ErrActivityRequestInvalid
	}
	if filter.Page == 0 {
		filter.Page = 1
	}
	if filter.PageSize == 0 {
		filter.PageSize = 20
	}
	repo, ok := s.repo.(ActivityAdminRechargesRepository)
	if !ok {
		return nil, errors.New("activity admin recharge repository is unavailable")
	}
	return repo.ListAdminRecordRecharges(ctx, kind, id, filter)
}
