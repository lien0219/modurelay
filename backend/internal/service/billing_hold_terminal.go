package service

import (
	"context"
	"log/slog"
	"strings"
	"time"
)

// The HTTP result is diagnostic, not proof of non-consumption. Only the
// allowlisted fields below survive, never a request body or an error message.
type HoldHTTPReturn struct {
	Status     int               `json:"status"`
	HandedOff  bool              `json:"handed_off"`
	Attempts   []HoldHTTPAttempt `json:"attempts,omitempty"`
	Incomplete bool              `json:"incomplete,omitempty"`
}

type HoldHTTPAttempt struct {
	AccountID  int64  `json:"account_id"`
	UpstreamID string `json:"upstream_request_id,omitempty"`
	Status     int    `json:"upstream_status_code"`
}

func (r *InflightReservation) ObserveHTTPReturn(status int, attempts []*OpsUpstreamErrorEvent) {
	// No extra SQL on normal success, Redis, verified non-dispatch or rejection.
	if !r.IsDurableBalance() || (!r.dispatched.Load() && r.unknownAttempts.Load() == 0) {
		return
	}
	// Capture the response now. The worker may finish before or after the
	// handler; decide whether persistence succeeded at the final reference.
	result := &HoldHTTPReturn{Status: status, HandedOff: r.handoff.Load() != nil}
	const maxAttempts = 16
	if len(attempts) > maxAttempts {
		result.Incomplete = true
		attempts = attempts[len(attempts)-maxAttempts:]
	}
	for _, a := range attempts {
		if a == nil || a.SkipMonitoring {
			result.Incomplete = true
			continue
		}
		if a.DroppedEarlierAttempts != 0 {
			result.Incomplete = true
		}
		id := strings.TrimSpace(a.UpstreamRequestID)
		if len(id) > 255 || strings.ContainsRune(id, 0) {
			id = ""
			result.Incomplete = true
		}
		result.Attempts = append(result.Attempts, HoldHTTPAttempt{a.AccountID, id, a.UpstreamStatusCode})
	}
	r.proofMu.Lock()
	r.terminal = result
	r.proofMu.Unlock()
}

func (r *InflightReservation) recordUnsettledHTTP(ctx context.Context) {
	r.proofMu.Lock()
	terminal := r.terminal
	r.proofMu.Unlock()
	if terminal == nil {
		return
	}
	if receipt := r.handoff.Load(); receipt != nil {
		if terminal.Status >= 200 && terminal.Status < 400 {
			if !receipt.persisted.Load() {
				billingInflightCounters.unconfirmedHandoffs.Add(1)
			} else if !terminal.Incomplete && len(terminal.Attempts) == 0 {
				return
			}
		}
		terminal.HandedOff = true
	}
	store, ok := r.durable.(interface {
		RecordUnsettledHTTP(context.Context, int64, string, HoldHTTPReturn) error
	})
	if !ok {
		return
	}
	bounded, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
	defer cancel()
	if err := store.RecordUnsettledHTTP(bounded, r.userID, r.requestID, *terminal); err != nil {
		billingInflightCounters.terminalErrors.Add(1)
		slog.Warn("billing.hold_terminal_unconfirmed", "user_id", r.userID, "reservation_id", r.requestID, "error", err)
	}
}
