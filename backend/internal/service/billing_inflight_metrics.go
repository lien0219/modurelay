package service

import (
	"errors"
	"strconv"
	"sync/atomic"
)

// The repository and batch lane retain an internal reason until the service
// counts it and returns the public error. Implement Is, rather than wrapping
// the public ApplicationError, whose Is method matches the public reason even
// when it is wrapped by two different internal errors.
type durableBalanceBusyCause string

const (
	ErrDurableBalanceWalletLockBusy    durableBalanceBusyCause = "durable balance wallet lock is contended"
	ErrDurableBalanceSettlementBacklog durableBalanceBusyCause = "durable balance settlement backlog is aged"
	errDurableBalanceReservedQueue     durableBalanceBusyCause = "durable balance reserved lane is busy"
	errDurableBalanceAdaptiveQueue     durableBalanceBusyCause = "durable balance adaptive queue is busy"
)

func (e durableBalanceBusyCause) Error() string        { return string(e) }
func (e durableBalanceBusyCause) Is(target error) bool { return target == ErrBillingAdmissionBusy }

// Count rejected attempts, not unique bills. Never label by user or request.
func ObserveBlockedHoldSettlement() { billingInflightCounters.blockedSettlements.Add(1) }

// Count cleanup attempts, not records. PostgreSQL 53200 can indicate either
// shared lock-table exhaustion or other memory pressure, not necessarily both.
func observeDedupArchiveError(err error) {
	billingInflightCounters.archiveErrors.Add(1)
	if isCleanupPressure(err) {
		billingInflightCounters.archivePressure.Add(1)
	}
}

func observeOpsCleanupError(err error) {
	billingInflightCounters.opsCleanupErrors.Add(1)
	if isCleanupPressure(err) {
		billingInflightCounters.opsCleanupPressure.Add(1)
	}
}

func isCleanupPressure(err error) bool {
	var state interface{ SQLState() string }
	if errors.As(err, &state) {
		switch state.SQLState() {
		case "53200", "55P03", "40P01":
			return true
		}
	}
	return false
}

type billingInflightReservationCounters struct {
	unconfirmedHandoffs          atomic.Uint64
	usageCleanupErrors           atomic.Uint64
	opsCleanupErrors             atomic.Uint64
	opsCleanupPressure           atomic.Uint64
	archiveErrors                atomic.Uint64
	archivePressure              atomic.Uint64
	terminalErrors               atomic.Uint64
	waiverErrors                 atomic.Uint64
	blockedSettlements           atomic.Uint64
	attempts                     atomic.Uint64
	admitted                     atomic.Uint64
	rejected                     atomic.Uint64
	busyLocalUser                atomic.Uint64
	busyLocalCapacity            atomic.Uint64
	localWaits                   atomic.Uint64
	localWaitAdmitted            atomic.Uint64
	busyWalletLock               atomic.Uint64
	busySettlementBacklog        atomic.Uint64
	busyReservedQueue            atomic.Uint64
	busyUnclassified             atomic.Uint64
	invalidBalanceReads          atomic.Uint64
	walletRetryAttempts          atomic.Uint64
	walletRetryAdmitted          atomic.Uint64
	releaseErrors                atomic.Uint64
	rejectionReleases            atomic.Uint64
	pendingReview                atomic.Uint64
	storeErrors                  atomic.Uint64
	durationNanos                atomic.Uint64
	batchEligibilityGroups       atomic.Uint64
	batchEligibilityItems        atomic.Uint64
	batchHoldGroups              atomic.Uint64
	batchHoldItems               atomic.Uint64
	batchHoldErrors              atomic.Uint64
	batchHoldLockBusy            atomic.Uint64
	batchWalletRetryAttempts     atomic.Uint64
	batchWalletRetryAdmitted     atomic.Uint64
	batchWalletRetryBudgetDenied atomic.Uint64
	batchHoldBacklogBusy         atomic.Uint64
	batchQueues                  [2]balanceBatchQueueCounters
	batchAbandonedReleased       atomic.Uint64
}

var billingInflightCounters billingInflightReservationCounters

type balanceBatchQueueCounters struct {
	full, timeout, withdrawn atomic.Uint64
}

func balanceBatchQueueCountersFor(item DurableBalanceBatchItem) *balanceBatchQueueCounters {
	if item.ReservationID != "" {
		return &billingInflightCounters.batchQueues[1]
	}
	return &billingInflightCounters.batchQueues[0]
}

func rejectBalanceBatchQueueFull(cause durableBalanceBusyCause, item DurableBalanceBatchItem) error {
	balanceBatchQueueCountersFor(item).full.Add(1)
	return cause
}

func rejectBalanceBatchQueueWait(cause durableBalanceBusyCause, item DurableBalanceBatchItem) error {
	balanceBatchQueueCountersFor(item).timeout.Add(1)
	return cause
}

// Count only a refusal delivered to an admission call, not every rejected
// item in a batch whose waiter might have canceled. Legacy/bare errors remain
// visible without pretending to know which condition produced them.
func (c *billingInflightReservationCounters) countStoreBusy(err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrDurableBalanceWalletLockBusy):
		c.busyWalletLock.Add(1)
	case errors.Is(err, ErrDurableBalanceSettlementBacklog):
		c.busySettlementBacklog.Add(1)
	case errors.Is(err, errDurableBalanceAdaptiveQueue):
		c.busyLocalCapacity.Add(1)
	case errors.Is(err, errDurableBalanceReservedQueue):
		c.busyReservedQueue.Add(1)
	case errors.Is(err, ErrBillingAdmissionBusy):
		c.busyUnclassified.Add(1)
	default:
		return false
	}
	return true
}

// billingInflightReservationMetricSnapshot returns process-local monotonic
// counters. Scrapers must retain instance identity and rate/increase each
// series before aggregation.
func billingInflightReservationMetricSnapshot() map[string]float64 {
	c := &billingInflightCounters
	user, capacity := c.busyLocalUser.Load(), c.busyLocalCapacity.Load()
	wallet, backlog := c.busyWalletLock.Load(), c.busySettlementBacklog.Load()
	queue, unclassified := c.busyReservedQueue.Load(), c.busyUnclassified.Load()
	queueFull := c.batchQueues[0].full.Load() + c.batchQueues[1].full.Load()
	queueTimeout := c.batchQueues[0].timeout.Load() + c.batchQueues[1].timeout.Load()
	out := map[string]float64{
		"modurelay_billing_usage_cleanup_errors_total":                            float64(c.usageCleanupErrors.Load()),
		"modurelay_ops_log_cleanup_errors_total":                                  float64(c.opsCleanupErrors.Load()),
		"modurelay_ops_log_cleanup_pressure_total":                                float64(c.opsCleanupPressure.Load()),
		"modurelay_billing_dedup_archive_errors_total":                            float64(c.archiveErrors.Load()),
		"modurelay_billing_dedup_archive_pressure_total":                          float64(c.archivePressure.Load()),
		"modurelay_billing_holds_unconfirmed_handoffs_total":                      float64(c.unconfirmedHandoffs.Load()),
		"modurelay_billing_holds_terminal_errors_total":                           float64(c.terminalErrors.Load()),
		"modurelay_billing_holds_waiver_errors_total":                             float64(c.waiverErrors.Load()),
		"modurelay_billing_holds_blocked_settlements_total":                       float64(c.blockedSettlements.Load()),
		"modurelay_billing_inflight_reservation_local_waits_total":                float64(c.localWaits.Load()),
		"modurelay_billing_inflight_reservation_local_wait_admitted_total":        float64(c.localWaitAdmitted.Load()),
		"modurelay_billing_inflight_batch_wallet_retry_attempts_total":            float64(c.batchWalletRetryAttempts.Load()),
		"modurelay_billing_inflight_batch_wallet_retry_admitted_items_total":      float64(c.batchWalletRetryAdmitted.Load()),
		"modurelay_billing_inflight_batch_wallet_retry_budget_denied_items_total": float64(c.batchWalletRetryBudgetDenied.Load()),
		"modurelay_billing_inflight_reservation_wallet_retry_attempts_total":      float64(c.walletRetryAttempts.Load()),
		"modurelay_billing_inflight_reservation_wallet_retry_admitted_total":      float64(c.walletRetryAdmitted.Load()),
		"modurelay_billing_primary_balance_invalid_reads_total":                   float64(c.invalidBalanceReads.Load()),
		"modurelay_billing_inflight_batch_lock_busy_items_total":                  float64(billingInflightCounters.batchHoldLockBusy.Load()),
		"modurelay_billing_inflight_batch_backlog_busy_items_total":               float64(billingInflightCounters.batchHoldBacklogBusy.Load()),
		"modurelay_billing_inflight_batch_reserve_errors_total":                   float64(billingInflightCounters.batchHoldErrors.Load()),
		"modurelay_billing_inflight_batch_queue_busy_total":                       float64(queueFull + queueTimeout),
		"modurelay_billing_inflight_batch_queue_full_total":                       float64(queueFull),
		"modurelay_billing_inflight_batch_queue_timeout_total":                    float64(queueTimeout),
		"modurelay_billing_inflight_batch_balance_reads_total":                    float64(billingInflightCounters.batchEligibilityGroups.Load()),
		"modurelay_billing_inflight_batch_balance_read_items_total":               float64(billingInflightCounters.batchEligibilityItems.Load()),
		"modurelay_billing_inflight_batch_reserve_attempts_total":                 float64(billingInflightCounters.batchHoldGroups.Load()),
		"modurelay_billing_inflight_batch_reserve_items_total":                    float64(billingInflightCounters.batchHoldItems.Load()),
		"modurelay_billing_inflight_batch_abandoned_released_total":               float64(billingInflightCounters.batchAbandonedReleased.Load()),
		"modurelay_billing_inflight_reservation_busy_total":                       float64(user + capacity + wallet + backlog + queue + unclassified),
		"modurelay_billing_inflight_reservation_busy_local_user_total":            float64(user),
		"modurelay_billing_inflight_reservation_busy_local_capacity_total":        float64(capacity),
		"modurelay_billing_inflight_reservation_busy_wallet_lock_total":           float64(wallet),
		"modurelay_billing_inflight_reservation_busy_settlement_backlog_total":    float64(backlog),
		"modurelay_billing_inflight_reservation_busy_reserved_queue_total":        float64(queue),
		"modurelay_billing_inflight_reservation_busy_unclassified_total":          float64(unclassified),
		"modurelay_billing_inflight_reservation_pending_review_total":             float64(c.pendingReview.Load()),
		"modurelay_billing_inflight_reservation_rejection_releases_total":         float64(c.rejectionReleases.Load()),
		"modurelay_billing_inflight_reservation_release_errors_total":             float64(billingInflightCounters.releaseErrors.Load()),
		"modurelay_billing_inflight_reservation_attempts_total":                   float64(billingInflightCounters.attempts.Load()),
		"modurelay_billing_inflight_reservation_admitted_total":                   float64(billingInflightCounters.admitted.Load()),
		"modurelay_billing_inflight_reservation_rejected_total":                   float64(billingInflightCounters.rejected.Load()),
		"modurelay_billing_inflight_reservation_store_errors_total":               float64(billingInflightCounters.storeErrors.Load()),
		"modurelay_billing_inflight_reservation_duration_seconds_total":           float64(billingInflightCounters.durationNanos.Load()) / 1e9,
	}
	// Shared primary gauges: aggregate across replicas with max, not sum.
	if s := lastHoldPatrol.Load(); s != nil {
		out["modurelay_billing_holds_retained_usage"] = float64(s.RetainedUsage)
		out["modurelay_billing_holds_patrol_only"] = 0
		if s.PatrolOnly {
			out["modurelay_billing_holds_patrol_only"] = 1
		}
		out["modurelay_billing_holds_late_charges_24h"] = float64(s.LateCharges)
		out["modurelay_billing_holds_conflicts"] = float64(s.Conflicts)
		out["modurelay_billing_holds_conflict_usd"], _ = strconv.ParseFloat(s.ConflictUSD, 64)
		out["modurelay_billing_holds_elevated_users"] = float64(s.ElevatedUsers)
		out["modurelay_billing_holds_critical_users"] = float64(s.CriticalUsers)
		out["modurelay_billing_holds_aged"] = float64(s.Aged)
		out["modurelay_billing_holds_aged_usd"], _ = strconv.ParseFloat(s.AgedUSD, 64)
		out["modurelay_billing_holds_oldest_seconds"] = float64(s.OldestSeconds)
		out["modurelay_billing_holds_marked_review"] = float64(s.MarkedReview)
		out["modurelay_billing_holds_unresolved_day"] = float64(s.UnresolvedDay)
		out["modurelay_billing_holds_missing_proof"] = float64(s.MissingProof)
		out["modurelay_billing_holds_missing_usd"], _ = strconv.ParseFloat(s.MissingUSD, 64)
		out["modurelay_billing_holds_blocked_users"] = float64(s.BlockedUsers)
		out["modurelay_billing_holds_pending"] = float64(s.Pending)
		out["modurelay_billing_holds_oldest_pending_seconds"] = float64(s.OldestPending)
		out["modurelay_billing_holds_repeated"] = float64(s.Repeated)
		out["modurelay_billing_holds_sample_timestamp_seconds"] = float64(s.SampledAt)
	}
	out["modurelay_billing_holds_denial_streaks_total"] = float64(holdDenialStreaks.Load())
	out["modurelay_billing_holds_depleted_streaks_total"] = float64(holdDepletedStreaks.Load())
	out["modurelay_billing_holds_pressure_dropped_total"] = float64(holdPressureDropped.Load())
	out["modurelay_billing_holds_patrol_errors_total"] = float64(holdPatrolErrors.Load())
	out["modurelay_billing_holds_proof_retries_total"] = float64(holdProofRetries.Load())
	out["modurelay_billing_holds_proof_exhausted_total"] = float64(holdProofRetriesLost.Load())
	return out
}
