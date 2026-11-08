package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"
)

const opsBillingReconciliationJobName = "ops_billing_reconciliation"

func (c *OpsMetricsCollector) reconcileBillingUsage() time.Duration {
	if c == nil || c.opsRepo == nil {
		return 15 * time.Second
	}
	repo, ok := c.opsRepo.(OpsBillingReconciliationRepository)
	if !ok {
		return 15 * time.Second
	}
	startedAt := time.Now().UTC()
	ctx, cancel := context.WithTimeout(c.billingContext(), 5*time.Second)
	defer cancel()
	var err error
	var snapshot *OpsBillingReconciliation
	if runner, supported := c.opsRepo.(OpsBillingReconciliationRunner); supported {
		var run *OpsBillingReconciliationRun
		run, err = runner.RunBillingReconciliation(ctx, startedAt)
		if err == nil && run != nil {
			if run.Skipped {
				return time.Second
			}
			snapshot = run.Snapshot
		}
	} else {
		err = repo.ReconcileBillingUsage(ctx, startedAt)
		if err == nil {
			snapshot, err = repo.GetBillingReconciliation(ctx)
		}
	}
	finishedAt := time.Now().UTC()
	duration := finishedAt.Sub(startedAt).Milliseconds()
	input := &OpsUpsertJobHeartbeatInput{JobName: opsBillingReconciliationJobName, LastRunAt: &startedAt, LastDurationMs: &duration}
	reason := ""
	switch {
	case err != nil:
		reason = "query_failed"
		if errors.Is(err, context.DeadlineExceeded) {
			reason = "database_timeout"
		}
	case snapshot == nil:
		reason = "not_started"
	case billingSnapshotReason(snapshot.CheckedAt, finishedAt) != "":
		reason = billingSnapshotReason(snapshot.CheckedAt, finishedAt)
	case billingSnapshotReason(snapshot.OperationalCheckedAt, finishedAt) != "":
		reason = billingSnapshotReason(snapshot.OperationalCheckedAt, finishedAt)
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
		integrity := "complete"
		switch {
		case snapshot.Truncated:
			integrity = "incomplete_scan"
		case snapshot.ArchiveCoverageIncomplete:
			integrity = "coverage_incomplete"
		case snapshot.ObservationUnpersisted > 0 || billingHasRecordingGap(snapshot):
			integrity = "recording_gap"
		case snapshot.OperationalState != "Available":
			integrity = "coverage_incomplete"
		}
		result := fmt.Sprintf("complete; integrity=%s; incremental_scanned=%d", integrity, snapshot.Scanned)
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
	if err != nil {
		return 5 * time.Second
	}
	if snapshot != nil && snapshot.Backlog {
		return 250 * time.Millisecond
	}
	return 15 * time.Second
}
