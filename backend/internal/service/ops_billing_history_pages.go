package service

import (
	"context"
	"errors"
	"time"
)

// OpsBillingHistoryRepository powers pageable, read-only full history. The
// monitoring snapshot is intentionally not used as a list data source.
type OpsBillingHistoryRepository interface {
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
	Total    int64                   `json:"total"`
	Page     int                     `json:"page"`
	PageSize int                     `json:"page_size"`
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
