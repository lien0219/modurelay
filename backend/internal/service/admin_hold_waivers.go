package service

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// A waiver is a platform decision, never an attestation about upstream usage.
// Scope is one wallet, including when a single reservation is selected.
type HoldWaiverItem struct {
	ReservationID string `json:"reservation_id"`
	ErrorID       int64  `json:"error_id"`
	Snapshot      string `json:"snapshot"`
}

type HoldWaiverRequest struct {
	ID             uuid.UUID        `json:"id"`
	Reason         string           `json:"reason"`
	ExpectedUSD    string           `json:"expected_usd"`
	ConfirmDrained bool             `json:"confirm_drained"`
	AcceptCost     bool             `json:"accept_cost"`
	Items          []HoldWaiverItem `json:"items"`
}

func (w HoldWaiverRequest) Valid() bool {
	if w.ID == uuid.Nil || !w.AcceptCost || !w.ConfirmDrained || w.ExpectedUSD == "" || len(w.ExpectedUSD) > 34 || len(w.Items) == 0 || len(w.Items) > 100 {
		return false
	}
	switch w.Reason {
	case "upstream_failure", "no_statement", "legacy_holds", "goodwill":
	default:
		return false
	}
	seen := make(map[string]bool, len(w.Items))
	for _, item := range w.Items {
		id, err := uuid.Parse(item.ReservationID)
		if err != nil || id == uuid.Nil || id.String() != item.ReservationID || seen[item.ReservationID] || item.ErrorID <= 0 || len(item.Snapshot) != 64 {
			return false
		}
		seen[item.ReservationID] = true
	}
	return true
}

type HoldWaiverReceipt struct {
	ID             uuid.UUID `json:"id"`
	UserID         int64     `json:"user_id"`
	ActorID        int64     `json:"actor_id"`
	Reason         string    `json:"reason"`
	AmountUSD      string    `json:"amount_usd"`
	ReservationIDs []string  `json:"reservation_ids"`
	CreatedAt      time.Time `json:"created_at"`
}

type AdminHoldWaivers interface {
	CanWaiveBalanceHolds() bool
	holdWaiverStore
}

type holdWaiverStore interface {
	WaiveBalanceHolds(context.Context, int64, int64, HoldWaiverRequest) (*HoldWaiverReceipt, error)
	ListHoldWaivers(context.Context, int64, int) ([]HoldWaiverReceipt, error)
}

func (s *adminServiceImpl) CanWaiveBalanceHolds() bool {
	return s.holdMode() == "postgres"
}

func (s *adminServiceImpl) WaiveBalanceHolds(ctx context.Context, actor, uid int64, w HoldWaiverRequest) (*HoldWaiverReceipt, error) {
	store, ok := s.userRepo.(holdWaiverStore)
	if !ok || !s.CanWaiveBalanceHolds() || actor <= 0 || uid <= 0 || !w.Valid() {
		return nil, ErrBillingServiceUnavailable
	}
	return store.WaiveBalanceHolds(ctx, actor, uid, w)
}

func (s *adminServiceImpl) ListHoldWaivers(ctx context.Context, uid int64, offset int) ([]HoldWaiverReceipt, error) {
	store, ok := s.userRepo.(holdWaiverStore)
	if !ok || uid <= 0 || offset < 0 {
		return nil, ErrBillingServiceUnavailable
	}
	return store.ListHoldWaivers(ctx, uid, offset)
}
