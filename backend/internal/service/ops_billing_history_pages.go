package service

import (
	"context"
	"errors"
	"time"
)

// OpsBillingHistoryRepository powers pageable, read-only full history. The
// monitoring snapshot is intentionally not used as a list data source.
type OpsBillingHistoryRepository interface {
	GetBillingCenterHealth(context.Context) (*OpsBillingCenterHealth, error)
	ListBillingCenterLedgerFindings(context.Context, int, int) (*OpsBillingLedgerPage, error)
	ListBillingCenterRecordingGaps(context.Context, int, int) (*OpsBillingGapPage, error)
}

type OpsBillingLedgerPage struct {
	Items    []OpsAccountLedgerFinding `json:"items"`
	Total    int64                     `json:"total"`
	Page     int                       `json:"page"`
	PageSize int                       `json:"page_size"`
}
type OpsBillingGapPage struct {
	Items    []OpsBillingRecordingGap `json:"items"`
	Total    int64                    `json:"total"`
	Page     int                      `json:"page"`
	PageSize int                      `json:"page_size"`
}

func (s *OpsService) billingHistoryRepository(ctx context.Context) (OpsBillingHistoryRepository, error) {
	repo, err := s.billingCenterRepo(ctx)
	if err != nil {
		return nil, err
	}
	pager, ok := repo.(OpsBillingHistoryRepository)
	if !ok {
		return nil, errors.New("billing history repository unavailable")
	}
	return pager, nil
}

func (s *OpsService) ListBillingCenterLedgerFindings(ctx context.Context, page, size int) (*OpsBillingLedgerPage, error) {
	page, size, err := NormalizeBillingCenterPage(page, size)
	if err != nil {
		return nil, err
	}
	repo, err := s.billingHistoryRepository(ctx)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	return repo.ListBillingCenterLedgerFindings(ctx, page, size)
}

func (s *OpsService) ListBillingCenterRecordingGaps(ctx context.Context, page, size int) (*OpsBillingGapPage, error) {
	page, size, err := NormalizeBillingCenterPage(page, size)
	if err != nil {
		return nil, err
	}
	repo, err := s.billingHistoryRepository(ctx)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	return repo.ListBillingCenterRecordingGaps(ctx, page, size)
}

// OpsBillingCenterHealth is an inexpensive, bounded summary. It does not
// materialize the legacy history arrays, which were limited to 100 entries.
type OpsBillingCenterHealth struct {
	State                     string     `json:"state"`
	StateReason               string     `json:"state_reason,omitempty"`
	CheckedAt                 *time.Time `json:"checked_at"`
	WindowStart               *time.Time `json:"window_start"`
	WindowEnd                 *time.Time `json:"window_end"`
	Scanned                   int64      `json:"scanned"`
	Truncated                 bool       `json:"truncated"`
	Backlog                   bool       `json:"backlog"`
	LagSeconds                float64    `json:"lag_seconds"`
	ScannedTotal              int64      `json:"scanned_total"`
	RecoveredTotal            int64      `json:"recovered_total"`
	CursorCreatedAt           *time.Time `json:"cursor_created_at"`
	CursorID                  int64      `json:"cursor_id"`
	BatchSize                 int        `json:"batch_size"`
	ArchiveCoverageIncomplete bool       `json:"archive_coverage_incomplete"`
	MissingUsageLogs          *int64     `json:"missing_usage_logs"`
	AmountMismatches          *int64     `json:"amount_mismatches"`
	OperationalState          string     `json:"operational_state"`
	OperationalReason         string     `json:"operational_state_reason,omitempty"`
	OperationalCheckedAt      *time.Time `json:"operational_checked_at"`
	FailedSettlements         *int64     `json:"failed_settlements"`
	CompensationBacklog       *int64     `json:"compensation_backlog"`
	LedgerMismatches          *int64     `json:"ledger_mismatches"`
	UnacknowledgedGapCount    int64      `json:"unacknowledged_gap_count"`
}

func (s *OpsService) GetBillingCenterHealth(ctx context.Context) (*OpsBillingCenterHealth, error) {
	repo, err := s.billingHistoryRepository(ctx)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	result, err := repo.GetBillingCenterHealth(ctx)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	result.StateReason = billingSnapshotReason(result.CheckedAt, now)
	if result.StateReason == "" && result.Truncated {
		result.StateReason = "incomplete_scan"
	}
	if result.StateReason == "" && result.ArchiveCoverageIncomplete {
		result.StateReason = "coverage_incomplete"
	}
	result.State = "Available"
	if result.StateReason != "" {
		result.State = "Unknown"
		result.MissingUsageLogs, result.AmountMismatches = nil, nil
	}
	if reason := billingSnapshotReason(result.OperationalCheckedAt, now); reason != "" {
		result.OperationalReason = reason
	}
	if result.OperationalReason == "" && result.UnacknowledgedGapCount > 0 {
		result.OperationalReason = "recording_gap"
	}
	result.OperationalState = "Available"
	if result.OperationalReason != "" {
		result.OperationalState = "Unknown"
		result.FailedSettlements, result.CompensationBacklog, result.LedgerMismatches = nil, nil, nil
	}
	return result, nil
}
