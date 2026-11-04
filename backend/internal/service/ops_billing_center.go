package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

// The billing center is an optional READ-SIDE projection. It must never write
// balances, replay settlements, or change deduplication/usage-log semantics.
type OpsBillingCenterRepository interface {
	BillingCenterSchemaReady(context.Context) (bool, error)
	ListBillingCenterFindings(context.Context, OpsBillingFindingFilter) (*OpsBillingFindingPage, error)
	GetBillingCenterFinding(context.Context, int64) (*OpsBillingFindingDetail, error)
	ListBillingCenterOperations(context.Context, OpsBillingOperationFilter) (*OpsBillingOperationPage, error)
	GetBillingCenterSummary(context.Context) (*OpsBillingCenterSummary, error)
	ListBillingCenterReviews(context.Context, int64) ([]OpsBillingFinancialReview, error)
	ListBillingCenterReviewHistory(context.Context, int, int) (*OpsBillingReviewHistoryPage, error)
	InsertBillingCenterReview(context.Context, int64, int64, OpsBillingReviewInput) error
}

type OpsBillingFindingFilter struct {
	Page      int
	PageSize  int
	State     string
	Kind      string
	RequestID string
}
type OpsBillingFindingRow struct {
	ID             int64      `json:"id"`
	SettlementID   int64      `json:"settlement_id"`
	RequestID      string     `json:"request_id"`
	Kind           string     `json:"kind"`
	Classification string     `json:"classification"`
	ExpectedCost   string     `json:"expected_cost"`
	ActualCost     *string    `json:"actual_cost"`
	Difference     *string    `json:"difference"`
	FirstSeenAt    time.Time  `json:"first_seen_at"`
	LastSeenAt     time.Time  `json:"last_seen_at"`
	ResolvedAt     *time.Time `json:"resolved_at"`
}
type OpsBillingFindingPage struct {
	Items    []OpsBillingFindingRow `json:"items"`
	Total    int64                  `json:"total"`
	Page     int                    `json:"page"`
	PageSize int                    `json:"page_size"`
}
type OpsBillingFindingDetail struct {
	OpsBillingFindingRow
	RequestCreatedAt    *time.Time `json:"request_created_at"`
	APIKeyID            *int64     `json:"api_key_id"`
	UsageLogID          *int64     `json:"usage_log_id"`
	UserID              *int64     `json:"user_id"`
	AccountID           *int64     `json:"account_id"`
	Model               *string    `json:"model"`
	RequestedModel      *string    `json:"requested_model"`
	UpstreamModel       *string    `json:"upstream_model"`
	InputTokens         *int64     `json:"input_tokens"`
	OutputTokens        *int64     `json:"output_tokens"`
	CacheCreationTokens *int64     `json:"cache_creation_tokens"`
	CacheReadTokens     *int64     `json:"cache_read_tokens"`
	RateMultiplier      *string    `json:"rate_multiplier"`
	BillingType         *int16     `json:"billing_type"`
	BalanceCost         *string    `json:"balance_cost"`
	SubscriptionCost    *string    `json:"subscription_cost"`
	AccountStatsCost    *string    `json:"account_stats_cost"`
	EvidenceStatus      string     `json:"evidence_status"`
}
type OpsBillingOperationFilter struct {
	Page      int
	PageSize  int
	State     string
	RequestID string
}
type OpsBillingOperationRow struct {
	ID        int64      `json:"id"`
	IntentID  int64      `json:"intent_id"`
	RequestID string     `json:"request_id"`
	UserID    int64      `json:"user_id"`
	APIKeyID  int64      `json:"api_key_id"`
	Operation string     `json:"operation"`
	State     string     `json:"state"`
	ErrorCode string     `json:"error_code"`
	Attempts  int        `json:"attempts"`
	CreatedAt time.Time  `json:"created_at"`
	CheckedAt *time.Time `json:"checked_at"`
}
type OpsBillingOperationPage struct {
	Items    []OpsBillingOperationRow `json:"items"`
	Total    int64                    `json:"total"`
	Page     int                      `json:"page"`
	PageSize int                      `json:"page_size"`
}
type OpsBillingCenterSummary struct {
	State                       string     `json:"state"`
	CheckedAt                   *time.Time `json:"checked_at"`
	AmountMismatches            *int64     `json:"amount_mismatches"`
	MissingUsageLogs            *int64     `json:"missing_usage_logs"`
	MicroVariances              int64      `json:"micro_variances"`
	UnacknowledgedGaps          int64      `json:"unacknowledged_gaps"`
	ManuallyConfirmedLossUSD    string     `json:"manually_confirmed_loss_usd"`
	ManuallyRecordedRecoveryUSD string     `json:"manually_recorded_recovery_usd"`
	ManuallyUnrecoveredLossUSD  string     `json:"manually_unrecovered_loss_usd"`
	ConfirmedReviewCount        int64      `json:"confirmed_review_count"`
}
type OpsBillingReviewInput struct {
	State            string `json:"state"`
	Note             string `json:"note"`
	EvidenceRef      string `json:"evidence_ref"`
	ConfirmedLossUSD string `json:"confirmed_loss_usd"`
	RecoveredUSD     string `json:"recovered_usd"`
}
type OpsBillingFinancialReview struct {
	ID               int64     `json:"id"`
	FindingID        int64     `json:"finding_id"`
	State            string    `json:"state"`
	Note             string    `json:"note"`
	EvidenceRef      string    `json:"evidence_ref"`
	ConfirmedLossUSD string    `json:"confirmed_loss_usd"`
	RecoveredUSD     string    `json:"recovered_usd"`
	ReviewerID       int64     `json:"reviewer_id"`
	CreatedAt        time.Time `json:"created_at"`
}

func NormalizeBillingCenterPage(page, pageSize int) (int, int, error) {
	if page < 0 || pageSize < 0 {
		return 0, 0, errors.New("invalid pagination")
	}
	if page == 0 {
		page = 1
	}
	if pageSize == 0 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	// Do not silently cap history at page 1000; only reject integer overflow.
	if page > 1 && page-1 > int(^uint(0)>>1)/pageSize {
		return 0, 0, errors.New("pagination offset overflow")
	}
	return page, pageSize, nil
}

func ValidateBillingReview(in *OpsBillingReviewInput) error {
	in.State = strings.TrimSpace(in.State)
	in.Note = strings.TrimSpace(in.Note)
	in.EvidenceRef = strings.TrimSpace(in.EvidenceRef)
	if len(in.Note) < 10 || len(in.Note) > 1000 || len(in.EvidenceRef) > 200 {
		return errors.New("review note must be 10-1000 characters; evidence reference at most 200")
	}
	switch in.State {
	case "needs_review", "precision_variance", "no_financial_loss", "confirmed_loss":
	default:
		return errors.New("invalid review state")
	}
	if in.ConfirmedLossUSD == "" {
		in.ConfirmedLossUSD = "0"
	}
	if in.RecoveredUSD == "" {
		in.RecoveredUSD = "0"
	}
	loss, err := decimal.NewFromString(in.ConfirmedLossUSD)
	if err != nil {
		return errors.New("invalid confirmed loss")
	}
	recovered, err := decimal.NewFromString(in.RecoveredUSD)
	if err != nil {
		return errors.New("invalid recovered amount")
	}
	ceiling := decimal.NewFromInt(999999999999)
	if loss.IsNegative() || recovered.IsNegative() || loss.GreaterThan(ceiling) || recovered.GreaterThan(ceiling) || loss.Exponent() < -8 || recovered.Exponent() < -8 || recovered.GreaterThan(loss) {
		return errors.New("loss and recovery must be nonnegative USD amounts with at most 8 decimal places; recovered cannot exceed loss")
	}
	if in.State == "confirmed_loss" {
		if loss.IsZero() || len(in.EvidenceRef) < 3 || strings.ContainsAny(in.EvidenceRef, "?=&@") {
			return errors.New("confirmed loss requires positive amount and safe evidence reference")
		}
	} else if !loss.IsZero() || !recovered.IsZero() {
		return errors.New("non-loss review cannot include financial amounts")
	}
	in.ConfirmedLossUSD = loss.StringFixed(8)
	in.RecoveredUSD = recovered.StringFixed(8)
	return nil
}
func (s *OpsService) billingCenterRepo(ctx context.Context) (OpsBillingCenterRepository, error) {
	if s == nil {
		return nil, errors.New("ops service unavailable")
	}
	if err := s.RequireMonitoringEnabled(ctx); err != nil {
		return nil, err
	}
	repo, ok := s.opsRepo.(OpsBillingCenterRepository)
	if !ok {
		return nil, errors.New("billing center repository unavailable")
	}
	return repo, nil
}
func (s *OpsService) ListBillingCenterFindings(ctx context.Context, filter OpsBillingFindingFilter) (*OpsBillingFindingPage, error) {
	repo, err := s.billingCenterRepo(ctx)
	if err != nil {
		return nil, err
	}
	filter.Page, filter.PageSize, err = NormalizeBillingCenterPage(filter.Page, filter.PageSize)
	if err != nil {
		return nil, err
	}
	if filter.State != "" && filter.State != "open" && filter.State != "resolved" && filter.State != "all" {
		return nil, errors.New("invalid state")
	}
	if filter.Kind != "" && filter.Kind != "amount_mismatch" && filter.Kind != "missing_usage_log" && filter.Kind != "all" {
		return nil, errors.New("invalid kind")
	}
	if len(filter.RequestID) > 255 {
		return nil, errors.New("request ID too long")
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	return repo.ListBillingCenterFindings(ctx, filter)
}
func (s *OpsService) GetBillingCenterFinding(ctx context.Context, id int64) (*OpsBillingFindingDetail, error) {
	if id <= 0 {
		return nil, errors.New("invalid finding ID")
	}
	repo, err := s.billingCenterRepo(ctx)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	return repo.GetBillingCenterFinding(ctx, id)
}
func (s *OpsService) ListBillingCenterOperations(ctx context.Context, filter OpsBillingOperationFilter) (*OpsBillingOperationPage, error) {
	repo, err := s.billingCenterRepo(ctx)
	if err != nil {
		return nil, err
	}
	filter.Page, filter.PageSize, err = NormalizeBillingCenterPage(filter.Page, filter.PageSize)
	if err != nil {
		return nil, err
	}
	if filter.State != "" && filter.State != "all" && filter.State != "queued" && filter.State != "manual_required" && filter.State != "resolved" {
		return nil, errors.New("invalid state")
	}
	if len(filter.RequestID) > 255 {
		return nil, errors.New("request ID too long")
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	return repo.ListBillingCenterOperations(ctx, filter)
}
func (s *OpsService) GetBillingCenterSummary(ctx context.Context) (*OpsBillingCenterSummary, error) {
	repo, err := s.billingCenterRepo(ctx)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	result, err := repo.GetBillingCenterSummary(ctx)
	if err != nil {
		return nil, err
	}
	if billingSnapshotReason(result.CheckedAt, time.Now().UTC()) != "" {
		result.State = "Unknown"
		result.AmountMismatches = nil
		result.MissingUsageLogs = nil
	} else {
		result.State = "Available"
	}
	return result, nil
}
func (s *OpsService) ListBillingCenterReviews(ctx context.Context, findingID int64) ([]OpsBillingFinancialReview, error) {
	if findingID <= 0 {
		return nil, errors.New("invalid finding ID")
	}
	repo, err := s.billingCenterRepo(ctx)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	return repo.ListBillingCenterReviews(ctx, findingID)
}
func (s *OpsService) RecordBillingCenterReview(ctx context.Context, findingID, actorID int64, in OpsBillingReviewInput) error {
	if findingID <= 0 || actorID <= 0 {
		return errors.New("invalid finding or reviewer")
	}
	if err := ValidateBillingReview(&in); err != nil {
		return err
	}
	repo, err := s.billingCenterRepo(ctx)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	return repo.InsertBillingCenterReview(ctx, findingID, actorID, in)
}

type OpsBillingReviewHistoryItem struct {
	OpsBillingFinancialReview
	RequestID       string `json:"request_id"`
	SettlementID    int64  `json:"settlement_id"`
	SourceAvailable bool   `json:"source_available"`
}
type OpsBillingReviewHistoryPage struct {
	Items    []OpsBillingReviewHistoryItem `json:"items"`
	Total    int64                         `json:"total"`
	Page     int                           `json:"page"`
	PageSize int                           `json:"page_size"`
}

func (s *OpsService) ListBillingCenterReviewHistory(ctx context.Context, page, size int) (*OpsBillingReviewHistoryPage, error) {
	page, size, err := NormalizeBillingCenterPage(page, size)
	if err != nil {
		return nil, err
	}
	repo, err := s.billingCenterRepo(ctx)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	return repo.ListBillingCenterReviewHistory(ctx, page, size)
}

// Billing center is part of Ops Monitoring and is available by default.
// No separate feature flag is necessary: migrations are applied at startup.
// Readiness is measured from the actual PostgreSQL schema, never guessed from
// an environment variable or a frontend build version.
type OpsBillingCenterAvailability struct {
	Enabled bool   `json:"enabled"`
	Reason  string `json:"reason,omitempty"`
}

func (s *OpsService) GetBillingCenterAvailability(ctx context.Context) (*OpsBillingCenterAvailability, error) {
	repo, err := s.billingCenterRepo(ctx)
	if err != nil {
		return &OpsBillingCenterAvailability{Enabled: false, Reason: "monitoring_unavailable"}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	ready, err := repo.BillingCenterSchemaReady(ctx)
	if err != nil {
		return nil, err
	}
	if !ready {
		return &OpsBillingCenterAvailability{Enabled: false, Reason: "migration_pending"}, nil
	}
	return &OpsBillingCenterAvailability{Enabled: true}, nil
}
