package service

import (
	"context"
	"errors"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/billingobserve"
)

const opsBillingSnapshotMaxAge = 3 * time.Minute

// A fixed reason vocabulary keeps database details out of the monitoring API.
func billingSnapshotReason(checkedAt *time.Time, now time.Time) string {
	if checkedAt == nil {
		return "not_started"
	}
	if checkedAt.After(now.Add(5 * time.Second)) {
		return "clock_skew"
	}
	if now.Sub(*checkedAt) >= opsBillingSnapshotMaxAge {
		return "stale"
	}
	return ""
}

// OpsBillingReconciliationRepository is an optional read-side capability. It
// never performs deductions, compensation, or Redis balance reads.
type OpsBillingReconciliationRepository interface {
	ReconcileBillingUsage(context.Context, time.Time) error
	GetBillingReconciliation(context.Context) (*OpsBillingReconciliation, error)
}

// The optional runner returns only the completed round's summary. Lock losers
// and backpressure skips must not refresh the shared success heartbeat.
type OpsBillingReconciliationRun struct {
	Snapshot   *OpsBillingReconciliation
	Skipped    bool
	SkipReason string
}
type OpsBillingReconciliationRunner interface {
	RunBillingReconciliation(context.Context, time.Time) (*OpsBillingReconciliationRun, error)
}

type OpsBillingFinding struct {
	ID           int64      `json:"id"`
	SettlementID int64      `json:"settlement_id"`
	RequestID    string     `json:"request_id"`
	Kind         string     `json:"kind"`
	ExpectedCost string     `json:"expected_cost"`
	ActualCost   *string    `json:"actual_cost"`
	FirstSeenAt  time.Time  `json:"first_seen_at"`
	LastSeenAt   time.Time  `json:"last_seen_at"`
	ResolvedAt   *time.Time `json:"resolved_at"`
}

type OpsBillingReconciliation struct {
	State                     string                    `json:"state"`
	StateReason               string                    `json:"state_reason,omitempty"`
	ServerTime                time.Time                 `json:"server_time"`
	StaleAfterSeconds         int64                     `json:"stale_after_seconds"`
	CheckedAt                 *time.Time                `json:"checked_at"`
	WindowStart               *time.Time                `json:"window_start"`
	WindowEnd                 *time.Time                `json:"window_end"`
	MissingUsageLogs          *int64                    `json:"missing_usage_logs"`
	AmountMismatches          *int64                    `json:"amount_mismatches"`
	Scanned                   int64                     `json:"scanned"`
	Truncated                 bool                      `json:"truncated"`
	Backlog                   bool                      `json:"backlog"`
	LagSeconds                float64                   `json:"lag_seconds"`
	ScannedTotal              int64                     `json:"scanned_total"`
	RecoveredTotal            int64                     `json:"recovered_total"`
	CursorCreatedAt           *time.Time                `json:"cursor_created_at"`
	CursorID                  int64                     `json:"cursor_id"`
	BatchSize                 int                       `json:"batch_size"`
	ArchiveCoverageIncomplete bool                      `json:"archive_coverage_incomplete"`
	Findings                  []OpsBillingFinding       `json:"findings"`
	OperationalState          string                    `json:"operational_state"`
	OperationalStateReason    string                    `json:"operational_state_reason,omitempty"`
	OperationalCheckedAt      *time.Time                `json:"operational_checked_at"`
	FailedSettlements         *int64                    `json:"failed_settlements"`
	CompensationBacklog       *int64                    `json:"compensation_backlog"`
	LedgerMismatches          *int64                    `json:"ledger_mismatches"`
	Operations                []OpsBillingOperation     `json:"operations"`
	LedgerFindings            []OpsAccountLedgerFinding `json:"ledger_findings"`
	RecordingGaps             []OpsBillingRecordingGap  `json:"recording_gaps"`
	ObservationUnpersisted    int64                     `json:"observation_unpersisted"`
}

type OpsBillingRecordingGap struct {
	InstanceID        string    `json:"instance_id"`
	MissedCount       int64     `json:"missed_count"`
	AcknowledgedCount int64     `json:"acknowledged_count"`
	FirstMissedAt     time.Time `json:"first_missed_at"`
	LastMissedAt      time.Time `json:"last_missed_at"`
	CoverageUnknown   bool      `json:"coverage_unknown,omitempty"`
}

type OpsBillingOperation struct {
	ID        int64      `json:"id"`
	IntentID  int64      `json:"intent_id"`
	RequestID string     `json:"request_id"`
	Operation string     `json:"operation"`
	State     string     `json:"state"`
	ErrorCode string     `json:"error_code"`
	Attempts  int        `json:"attempts"`
	CreatedAt time.Time  `json:"created_at"`
	CheckedAt *time.Time `json:"checked_at"`
}
type OpsAccountLedgerFinding struct {
	AccountType    string  `json:"account_type"`
	AccountID      int64   `json:"account_id"`
	Field          string  `json:"field"`
	OpeningAmount  string  `json:"opening_amount"`
	ExpectedAmount string  `json:"expected_amount"`
	ActualAmount   *string `json:"actual_amount"`
}
type OpsBillingOperationRepository interface {
	RetryBillingOperation(context.Context, int64, int64, string) error
}

func (s *OpsService) RetryBillingOperation(ctx context.Context, id, actorID int64, note string) error {
	if err := s.RequireMonitoringEnabled(ctx); err != nil {
		return err
	}
	repo, ok := s.opsRepo.(OpsBillingOperationRepository)
	if !ok {
		return errors.New("billing reconciliation unavailable")
	}
	return repo.RetryBillingOperation(ctx, id, actorID, note)
}

func (s *OpsService) GetBillingReconciliation(ctx context.Context) (*OpsBillingReconciliation, error) {
	unknown := &OpsBillingReconciliation{
		State: "Unknown", StateReason: "not_started", OperationalState: "Unknown", OperationalStateReason: "not_started",
		ServerTime: time.Now().UTC(), StaleAfterSeconds: int64(opsBillingSnapshotMaxAge.Seconds()),
		Findings: []OpsBillingFinding{}, RecordingGaps: []OpsBillingRecordingGap{}, ObservationUnpersisted: billingobserve.Pending(),
	}
	if s == nil {
		return unknown, nil
	}
	if err := s.RequireMonitoringEnabled(ctx); err != nil {
		return nil, err
	}
	repo, ok := s.opsRepo.(OpsBillingReconciliationRepository)
	if !ok {
		return unknown, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	result, err := repo.GetBillingReconciliation(ctx)
	if err != nil || result == nil {
		unknown.ServerTime = time.Now().UTC()
		unknown.StateReason, unknown.OperationalStateReason = "query_failed", "query_failed"
		return unknown, nil
	}
	runtimeUnavailable := false
	if s.metricsCollector != nil {
		runtime, runtimeErr := s.metricsCollector.ClusterRuntimeSnapshot(ctx)
		if runtimeErr != nil {
			runtimeUnavailable = true
		} else if runtime.BillingObservationUnpersisted > result.ObservationUnpersisted {
			result.ObservationUnpersisted = runtime.BillingObservationUnpersisted
		}
	}
	result.ServerTime = time.Now().UTC()
	result.StaleAfterSeconds = int64(opsBillingSnapshotMaxAge.Seconds())
	result.StateReason = billingSnapshotReason(result.CheckedAt, result.ServerTime)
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
	result.OperationalStateReason = billingSnapshotReason(result.OperationalCheckedAt, result.ServerTime)
	if result.OperationalStateReason == "" {
		switch {
		case runtimeUnavailable:
			result.OperationalStateReason = "runtime_unavailable"
		case result.ObservationUnpersisted > 0 || billingHasRecordingGap(result):
			result.OperationalStateReason = "recording_gap"
		case result.OperationalState != "Available":
			result.OperationalStateReason = "coverage_incomplete"
		}
	}
	if result.OperationalStateReason != "" {
		result.OperationalState = "Unknown"
		result.FailedSettlements, result.CompensationBacklog, result.LedgerMismatches = nil, nil, nil
	}
	return result, nil
}

func billingHasRecordingGap(result *OpsBillingReconciliation) bool {
	for _, gap := range result.RecordingGaps {
		if gap.MissedCount > gap.AcknowledgedCount || gap.CoverageUnknown {
			return true
		}
	}
	return false
}

type OpsBillingRecordingGapRepository interface {
	AcknowledgeBillingRecordingGap(context.Context, string, int64, string) error
}

func (s *OpsService) AcknowledgeBillingRecordingGap(ctx context.Context, instanceID string, actorID int64, note string) error {
	if err := s.RequireMonitoringEnabled(ctx); err != nil {
		return err
	}
	repo, ok := s.opsRepo.(OpsBillingRecordingGapRepository)
	if !ok {
		return errors.New("billing observation unavailable")
	}
	return repo.AcknowledgeBillingRecordingGap(ctx, instanceID, actorID, note)
}
func (s *OpsService) BillingObservationCounters() map[string]float64 {
	values := billingobserve.Counters()
	if s != nil {
		if source, ok := s.opsRepo.(interface{ BillingReconciliationCounters() map[string]float64 }); ok {
			for name, value := range source.BillingReconciliationCounters() {
				values[name] = value
			}
		}
	}
	return values
}

// BillingIntegrityMetrics exposes the small shared integrity summary used by
// Prometheus. It is deliberately read-only and bounded by the health query;
// instance metrics must not call this method because it consults shared state.
func (s *OpsService) BillingIntegrityMetrics(ctx context.Context) (map[string]float64, error) {
	result, err := s.GetBillingCenterHealth(ctx)
	if err != nil {
		return nil, err
	}
	available := 0.0
	if result != nil && result.State == "Available" && result.OperationalState == "Available" {
		available = 1
	}
	values := map[string]float64{
		"modurelay_billing_integrity_available": available,
	}
	if result != nil {
		values["modurelay_billing_recording_gaps_unreviewed"] = float64(result.UnacknowledgedGapCount)
	}
	return values, nil
}

type OpsBillingGapFlusher interface{ FlushBillingRecordingGaps(context.Context) }
