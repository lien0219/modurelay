package service

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync/atomic"
	"time"
)

// Only identifiers, never prompts, raw error bodies, credentials or caller
// contexts. This survives both delayed Ops logging and in-memory retries.
type HoldProofAttempt struct {
	AccountID int64  `json:"account_id"`
	RequestID string `json:"upstream_request_id"`
}
type HoldProofKeys struct {
	APIKeyID int64              `json:"api_key_id,omitempty"`
	ClientID string             `json:"client_request_id,omitempty"`
	Attempts []HoldProofAttempt `json:"attempts,omitempty"`
}

type holdAPIKeyContextKey struct{}

// WithHoldAPIKey scopes future conflict checks to the authenticated key.
func WithHoldAPIKey(ctx context.Context, keyID int64) context.Context {
	if keyID <= 0 {
		return ctx
	}
	return context.WithValue(ctx, holdAPIKeyContextKey{}, keyID)
}

// Only called for final decisions that are safe to release. In particular,
// neither a status code nor a stale hold can enqueue this work.
type balanceRecoveryStore interface {
	ReleaseProvenHolds(context.Context, int64, []string, string, ...HoldProofKeys) error
	RecoverBalanceHolds(context.Context) error
}

// Only the proof persistence stage may request a retry. A wallet conflict,
// inconsistent ledger or unknown supplier response never creates a new proof.
var ErrHoldProofWriteInterrupted = errors.New("hold proof persistence interrupted")

// The proof was persisted, not applied. Do not retry it as a missing write.
var ErrHoldRecoveryPaused = errors.New("hold recovery paused; release proof remains pending")

type retryHoldProof struct {
	uid      int64
	ids      []string
	keys     []HoldProofKeys
	kind     string
	attempts int
}

type holdRecoveryRuntime struct {
	balanceRecoveryStore
	queue chan retryHoldProof
}

func (r *holdRecoveryRuntime) ReleaseProvenHolds(ctx context.Context, uid int64, ids []string, kind string, keys ...HoldProofKeys) error {
	err := r.balanceRecoveryStore.ReleaseProvenHolds(ctx, uid, ids, kind, keys...)
	if errors.Is(err, ErrHoldProofWriteInterrupted) {
		copied := slices.Clone(keys)
		for i := range copied {
			copied[i].Attempts = slices.Clone(copied[i].Attempts)
		}
		r.enqueue(retryHoldProof{uid: uid, ids: slices.Clone(ids), kind: kind, keys: copied})
	}
	return err
}

func (r *holdRecoveryRuntime) enqueue(item retryHoldProof) {
	if item.attempts < 6 {
		select {
		case r.queue <- item:
			return
		default:
		}
	}
	holdProofRetriesLost.Add(uint64(len(item.ids)))
	slog.Error("billing.hold_proof_retry_exhausted", "user_id", item.uid, "count", len(item.ids))
}

// Retry only the captured terminal decision. This bounded, volatile buffer
// complements durable receipts; after a crash the independent patrol reports
// the missing evidence rather than guessing that the request was free.
func (r *holdRecoveryRuntime) retryPending(ctx context.Context) {
	for n := min(len(r.queue), 32); n > 0 && ctx.Err() == nil; n-- {
		item := <-r.queue
		item.attempts++
		holdProofRetries.Add(uint64(len(item.ids)))
		err := r.balanceRecoveryStore.ReleaseProvenHolds(ctx, item.uid, item.ids, item.kind, item.keys...)
		if errors.Is(err, ErrHoldProofWriteInterrupted) {
			r.enqueue(item)
		} else if err != nil && !errors.Is(err, ErrHoldRecoveryPaused) {
			slog.Warn("billing.hold_proof_retry_unconfirmed", "user_id", item.uid, "error", err)
		}
	}
}

// HoldPatrol is a shared database sample, never a release decision. USD is
// represented as a string until conversion for presentation to monitoring.
type HoldPatrol struct {
	PatrolOnly     bool    `json:"patrol_only"`
	RetainedUsage  int64   `json:"retained_usage"`
	MarkedReview   int64   `json:"marked_review"`
	UnresolvedDay  int64   `json:"unresolved_day"`
	LateCharges    int64   `json:"late_charges_24h"`
	AttentionUsers []int64 `json:"attention_users,omitempty"`
	Conflicts      int64   `json:"conflicts"`
	ConflictUSD    string  `json:"conflict_usd"`
	ElevatedUsers  int64   `json:"elevated_users"`
	CriticalUsers  int64   `json:"critical_users"`
	SampledAt      int64   `json:"sampled_at"`
	Aged           int64   `json:"aged"`
	AgedUSD        string  `json:"aged_usd"`
	OldestSeconds  int64   `json:"oldest_seconds"`
	MissingProof   int64   `json:"missing_proof"`
	MissingUSD     string  `json:"missing_usd"`
	BlockedUsers   int64   `json:"blocked_users"`
	Pending        int64   `json:"pending"`
	OldestPending  int64   `json:"oldest_pending"`
	Repeated       int64   `json:"repeated"`
}

type holdPatrolStore interface {
	SampleHoldPatrol(context.Context) (HoldPatrol, bool, error)
}

var lastHoldPatrol atomic.Pointer[HoldPatrol]
var holdPatrolErrors, holdProofRetries, holdProofRetriesLost atomic.Uint64

func pollHoldPatrol(ctx context.Context, store holdPatrolStore) {
	run, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	sample, fresh, err := store.SampleHoldPatrol(run)
	if err != nil {
		if ctx.Err() == nil {
			holdPatrolErrors.Add(1)
			slog.Warn("billing.hold_patrol_failed", "error", err)
		}
		return
	}
	if sample.SampledAt == 0 {
		return
	}
	lastHoldPatrol.Store(&sample)
	if fresh && (sample.LateCharges > 0 || sample.Conflicts > 0 || sample.CriticalUsers > 0 || sample.ElevatedUsers > 0 || sample.MissingProof > 0 || sample.BlockedUsers > 0 || sample.Repeated > 0 || sample.OldestPending >= 600) {
		slog.Warn("billing.hold_patrol_review_required", "late_charges_24h", sample.LateCharges, "conflicts", sample.Conflicts, "conflict_usd", sample.ConflictUSD, "elevated_users", sample.ElevatedUsers, "critical_users", sample.CriticalUsers, "marked_review", sample.MarkedReview, "unresolved_day", sample.UnresolvedDay, "missing_proof", sample.MissingProof, "missing_usd", sample.MissingUSD, "blocked_users", sample.BlockedUsers, "oldest_seconds", sample.OldestSeconds, "pending", sample.Pending, "repeated", sample.Repeated)
	}
}

func (s *BillingCacheService) startBalanceRecovery() {
	store, ok := s.admissionRepo.(balanceRecoveryStore)
	if !ok || !s.DurableBalanceReservationEnabled() {
		return
	}
	runtime := &holdRecoveryRuntime{balanceRecoveryStore: store, queue: make(chan retryHoldProof, 256)}
	s.recovery = runtime
	ctx, cancel := context.WithCancel(context.Background())
	s.stopRecovery = cancel
	if reader, ok := s.userRepo.(holdPressureStore); ok {
		shared, _ := s.cache.(holdPressureMerger)
		s.pressure = &holdPressure{store: reader, shared: shared, pending: make(chan int64, 128)}
	}
	s.cacheWriteWg.Go(func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				run, done := context.WithTimeout(ctx, 2*time.Second)
				runtime.retryPending(run)
				done()
				if s.pressure != nil && ctx.Err() == nil {
					s.pressure.check(ctx)
				}
			}
		}
	})
	// Use the normal primary for diagnostics, not the isolated admission pool.
	if patrol, ok := s.userRepo.(holdPatrolStore); ok {
		s.cacheWriteWg.Go(func() {
			ticker := time.NewTicker(time.Minute)
			defer ticker.Stop()
			for {
				pollHoldPatrol(ctx, patrol)
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
				}
			}
		})
	}
	s.cacheWriteWg.Go(func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			run, done := context.WithTimeout(ctx, 5*time.Second)
			err := store.RecoverBalanceHolds(run)
			done()
			if err != nil && ctx.Err() == nil {
				slog.Warn("billing.hold_recovery_failed", "error", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	})
}

func (r *InflightReservation) releaseNonBillable(ctx context.Context) error {
	if r.recovery == nil {
		return r.durable.ReleaseDurableBalance(ctx, r.userID, r.requestID)
	}
	kind := "never_sent"
	if r.confirmedRejections.Load() > 0 {
		kind = "all_rejected"
	}
	r.proofMu.Lock()
	keys := r.proofKeys
	r.proofMu.Unlock()
	return r.recovery.ReleaseProvenHolds(ctx, r.userID, []string{r.requestID}, kind, keys)
}

// A stale or failed sample must never look like a current zero backlog.
func RecentHoldPatrol() (HoldPatrol, bool) {
	s := lastHoldPatrol.Load()
	if s == nil || time.Since(time.Unix(s.SampledAt, 0)) > 3*time.Minute {
		return HoldPatrol{}, false
	}
	return *s, true
}
