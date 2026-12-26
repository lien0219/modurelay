package service

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type HoldCursor struct {
	WalletID           int64     `json:"user_id,omitempty"`
	Before             time.Time `json:"before"`
	AfterUserID        int64     `json:"after_user_id"`
	AfterReservationID uuid.UUID `json:"after_reservation_id"`
}

type HoldBatchRow struct {
	// Internal, recomputed under lock. Never exposed through scans or receipts.
	SettlementKey string `json:"-"`
	BalanceHoldReview
	UserID    int64  `json:"user_id"`
	Snapshot  string `json:"snapshot"`
	Reference string `json:"reference,omitempty"`
}

type HoldScan struct {
	ID    uuid.UUID      `json:"id"`
	Items []HoldBatchRow `json:"items"`
	Next  *HoldCursor    `json:"next,omitempty"`
}

type HoldBatchSelection struct {
	UserID        int64  `json:"user_id"`
	ReservationID string `json:"reservation_id"`
	Snapshot      string `json:"snapshot"`
	Reference     string `json:"reference"`
}

type HoldBatchRequest struct {
	ID       uuid.UUID            `json:"id"`
	Verified bool                 `json:"verified"`
	Items    []HoldBatchSelection `json:"items"`
}

type HoldBatchConfirmation struct {
	Digest         string `json:"digest"`
	Verified       bool   `json:"verified"`
	ConfirmDrained bool   `json:"confirm_drained"`
}

type HoldBatch struct {
	ID         uuid.UUID      `json:"id"`
	Digest     string         `json:"digest"`
	PreparedBy int64          `json:"prepared_by"`
	CreatedAt  time.Time      `json:"created_at"`
	ExpiresAt  time.Time      `json:"expires_at"`
	Expired    bool           `json:"expired"`
	AppliedBy  int64          `json:"applied_by,omitempty"`
	AppliedAt  *time.Time     `json:"applied_at,omitempty"`
	Count      int            `json:"count"`
	Users      int            `json:"users"`
	AmountUSD  string         `json:"amount_usd"`
	CanApply   bool           `json:"can_apply"`
	Items      []HoldBatchRow `json:"items,omitempty"`
}

// LateHoldCharge is diagnostic only. ReleasedUSD is the former hold, not a
// vendor price or an amount due. There is no proof or mutation token here.
type LateHoldCharge struct {
	Type          string          `json:"type"`
	UserID        int64           `json:"user_id"`
	ReservationID uuid.UUID       `json:"reservation_id"`
	ReleasedUSD   string          `json:"released_hold_usd"`
	Source        string          `json:"source"`
	ReleasedAt    time.Time       `json:"released_at"`
	DetectedAt    time.Time       `json:"detected_at"`
	Attempts      json.RawMessage `json:"billed_attempts"`
}

// History is always read from the primary, even when new admissions use
// Redis or reservations are disabled. This interface cannot release funds.
type AdminHoldBatchReader interface {
	ListLateHoldCharges(context.Context, int) ([]LateHoldCharge, error)
	ScanHoldBatch(context.Context, int64, HoldCursor) (*HoldScan, error)
	GetHoldBatch(context.Context, int64, uuid.UUID) (*HoldBatch, error)
	ListHoldBatches(context.Context, int) ([]HoldBatch, error)
}

type AdminHoldBatches interface {
	AdminHoldBatchReader
	PrepareHoldBatch(context.Context, int64, HoldBatchRequest) (*HoldBatch, error)
	ApplyHoldBatch(context.Context, int64, uuid.UUID, HoldBatchConfirmation) (*HoldBatch, error)
}

func (s *adminServiceImpl) HoldBatchReader() AdminHoldBatchReader {
	reader, _ := s.userRepo.(AdminHoldBatchReader)
	return reader
}

// Obtain the write capability independently on every mutation. A previously
// issued preview is never authority to operate in a non-durable mode.
func (s *adminServiceImpl) HoldBatches() (AdminHoldBatches, bool) {
	store, ok := s.userRepo.(AdminHoldBatches)
	if !ok || s.holdMode() != "postgres" {
		return nil, false
	}
	return store, true
}
