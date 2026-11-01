package service

import (
	"context"
	"fmt"
	"log"
	"time"
)

const opsBillingReconciliationJobName = "ops_billing_reconciliation"

func (c *OpsMetricsCollector) reconcileBillingUsage() {
	if c == nil || c.opsRepo == nil {
		return
	}
	repo, ok := c.opsRepo.(OpsBillingReconciliationRepository)
	if !ok {
		return
	}
	startedAt := time.Now().UTC()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := repo.ReconcileBillingUsage(ctx, startedAt)
	var snapshot *OpsBillingReconciliation
	if err == nil {
		snapshot, err = repo.GetBillingReconciliation(ctx)
	}
	finishedAt := time.Now().UTC()
	duration := finishedAt.Sub(startedAt).Milliseconds()
	input := &OpsUpsertJobHeartbeatInput{JobName: opsBillingReconciliationJobName, LastRunAt: &startedAt, LastDurationMs: &duration}
	reason := ""
	switch {
	case err != nil:
		reason = "query_failed"
	case snapshot == nil:
		reason = "not_started"
	case billingSnapshotReason(snapshot.CheckedAt, finishedAt) != "":
		reason = billingSnapshotReason(snapshot.CheckedAt, finishedAt)
	case snapshot.Truncated:
		reason = "incomplete_scan"
	case billingSnapshotReason(snapshot.OperationalCheckedAt, finishedAt) != "":
		reason = billingSnapshotReason(snapshot.OperationalCheckedAt, finishedAt)
	case snapshot.ObservationUnpersisted > 0 || billingHasRecordingGap(snapshot):
		reason = "recording_gap"
	case snapshot.OperationalState != "Available":
		reason = "coverage_incomplete"
	}
	if reason == "" {
		// A skipped overlapping scan must not refresh the watchdog using the
		// caller's clock. Only the actual completed snapshots prove success.
		completedAt := *snapshot.CheckedAt
		if snapshot.OperationalCheckedAt.Before(completedAt) {
			completedAt = *snapshot.OperationalCheckedAt
		}
		if completedAt.After(finishedAt) {
			completedAt = finishedAt
		}
		input.LastSuccessAt = &completedAt
		result := fmt.Sprintf("complete; incremental_scanned=%d", snapshot.Scanned)
		input.LastResult = &result
	} else {
		message := "Billing reconciliation unavailable: " + reason
		input.LastErrorAt, input.LastError = &finishedAt, &message
		log.Printf("[OpsBillingReconciliation] check unavailable (reason=%s)", reason)
	}
	// Heartbeat writes have their own deadline: a timed-out audit must still
	// leave a failure signal, independently of the general collector heartbeat.
	heartbeatCtx, heartbeatCancel := context.WithTimeout(context.Background(), opsMetricsCollectorHeartbeatTimeout)
	defer heartbeatCancel()
	if err := c.opsRepo.UpsertJobHeartbeat(heartbeatCtx, input); err != nil {
		log.Print("[OpsBillingReconciliation] heartbeat write failed")
	}
}
