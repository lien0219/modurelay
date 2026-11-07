package service

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

type billingWorkerRepository struct {
	OpsRepository
	entered chan context.Context
	closed  chan billingWorkerCloseContext
	flushes atomic.Int64
}

type billingWorkerCloseContext struct {
	err      error
	deadline time.Time
}

func (r *billingWorkerRepository) ReconcileBillingUsage(ctx context.Context, _ time.Time) error {
	r.entered <- ctx
	<-ctx.Done()
	return ctx.Err()
}

func (r *billingWorkerRepository) GetBillingReconciliation(context.Context) (*OpsBillingReconciliation, error) {
	return nil, nil
}

func (r *billingWorkerRepository) UpsertJobHeartbeat(context.Context, *OpsUpsertJobHeartbeatInput) error {
	return nil
}

func (r *billingWorkerRepository) FlushBillingRecordingGaps(context.Context) {
	r.flushes.Add(1)
}

func (r *billingWorkerRepository) CloseBillingObservations(ctx context.Context) {
	deadline, _ := ctx.Deadline()
	r.closed <- billingWorkerCloseContext{err: ctx.Err(), deadline: deadline}
}

func TestBillingWorkerStartsWithMonitoringDisabledAndStopCancelsInFlightAudit(t *testing.T) {
	repo := &billingWorkerRepository{entered: make(chan context.Context, 1), closed: make(chan billingWorkerCloseContext, 1)}
	collector := NewOpsMetricsCollector(repo, nil, nil, nil, nil, nil, &config.Config{})
	collector.Start()
	t.Cleanup(collector.Stop)
	var auditCtx context.Context
	select {
	case auditCtx = <-repo.entered:
	case <-time.After(time.Second):
		t.Fatal("billing worker did not start independently of monitoring")
	}
	stopped := make(chan struct{})
	go func() { collector.Stop(); close(stopped) }()
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("Stop did not cancel the active billing reconciliation")
	}
	require.ErrorIs(t, auditCtx.Err(), context.Canceled)
	select {
	case closeCtx := <-repo.closed:
		require.NoError(t, closeCtx.err, "final observation flush needs a fresh context after worker cancellation")
		require.Positive(t, time.Until(closeCtx.deadline))
		require.LessOrEqual(t, time.Until(closeCtx.deadline), 2*time.Second)
	case <-time.After(time.Second):
		t.Fatal("Stop did not close billing observations")
	}
	require.Positive(t, repo.flushes.Load(), "gap evidence must flush with monitoring disabled")
}

type billingGapBudgetRepository struct {
	OpsRepository
	deadline time.Time
}

func (r *billingGapBudgetRepository) FlushBillingRecordingGaps(ctx context.Context) {
	r.deadline, _ = ctx.Deadline()
}

type billingDisabledMonitoringSettings struct{ SettingRepository }

func (billingDisabledMonitoringSettings) GetValue(context.Context, string) (string, error) {
	return "false", nil
}

func TestRuntimeGapFlushHasOwnBudgetBeforeMonitoringGate(t *testing.T) {
	for _, tc := range []struct {
		name     string
		cfg      *config.Config
		settings SettingRepository
	}{
		{name: "ops disabled", cfg: &config.Config{}},
		{name: "monitoring disabled in UI", settings: billingDisabledMonitoringSettings{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &billingGapBudgetRepository{}
			collector := &OpsMetricsCollector{opsRepo: repo, cfg: tc.cfg, settingRepo: tc.settings}
			collector.publishRuntimeSample()
			require.False(t, repo.deadline.IsZero())
			require.Positive(t, time.Until(repo.deadline))
			require.LessOrEqual(t, time.Until(repo.deadline), 2*time.Second)
			require.Nil(t, collector.runtimeSnapshot)
		})
	}
}

type billingBacklogRepository struct {
	OpsRepository
	runs chan time.Time
}

func (r *billingBacklogRepository) ReconcileBillingUsage(context.Context, time.Time) error {
	r.runs <- time.Now()
	return nil
}

func (r *billingBacklogRepository) GetBillingReconciliation(context.Context) (*OpsBillingReconciliation, error) {
	now := time.Now().UTC()
	return &OpsBillingReconciliation{CheckedAt: &now, OperationalCheckedAt: &now, OperationalState: "Available", Backlog: true}, nil
}

func (r *billingBacklogRepository) UpsertJobHeartbeat(context.Context, *OpsUpsertJobHeartbeatInput) error {
	return nil
}

func TestBillingWorkerSchedulesBacklogBeforeNextMetricsMinute(t *testing.T) {
	repo := &billingBacklogRepository{runs: make(chan time.Time, 4)}
	collector := NewOpsMetricsCollector(repo, nil, nil, nil, nil, nil, &config.Config{})
	collector.Start()
	t.Cleanup(collector.Stop)
	var first time.Time
	for i := range 2 {
		select {
		case run := <-repo.runs:
			if i == 0 {
				first = run
			} else {
				require.GreaterOrEqual(t, run.Sub(first), 200*time.Millisecond, "backlog retries must yield between bounded batches")
			}
		case <-time.After(3 * time.Second):
			t.Fatal("backlog work waited for the metrics collection interval")
		}
	}
}
