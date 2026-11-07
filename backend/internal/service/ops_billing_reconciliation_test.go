package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/testutil"
	miniredis "github.com/alicebob/miniredis/v2"
	"github.com/stretchr/testify/require"
)

type billingReconciliationRepoStub struct {
	opsRepoMock
	snapshot   *OpsBillingReconciliation
	err        error
	heartbeats []*OpsUpsertJobHeartbeatInput
}

func (r *billingReconciliationRepoStub) UpsertJobHeartbeat(_ context.Context, input *OpsUpsertJobHeartbeatInput) error {
	r.heartbeats = append(r.heartbeats, input)
	return nil
}

func (r *billingReconciliationRepoStub) ReconcileBillingUsage(context.Context, time.Time) error {
	return r.err
}
func (r *billingReconciliationRepoStub) GetBillingReconciliation(context.Context) (*OpsBillingReconciliation, error) {
	return r.snapshot, r.err
}
func TestOpsBillingReconciliationUnknownCannotReportZero(t *testing.T) {
	now := time.Now()
	old := now.Add(-4 * time.Minute)
	zero := int64(0)
	for _, tc := range []struct {
		name      string
		at        *time.Time
		truncated bool
		err       error
		want      string
	}{
		{"fresh", &now, false, nil, "Available"}, {"stale", &old, false, nil, "Unknown"},
		{"never-run", nil, false, nil, "Unknown"}, {"incomplete", &now, true, nil, "Unknown"},
		{"database-error", &now, false, errors.New("db unavailable"), "Unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &OpsService{opsRepo: &billingReconciliationRepoStub{snapshot: &OpsBillingReconciliation{CheckedAt: tc.at, Truncated: tc.truncated, MissingUsageLogs: &zero, AmountMismatches: &zero}, err: tc.err}}
			result, err := svc.GetBillingReconciliation(context.Background())
			require.NoError(t, err)
			require.Equal(t, tc.want, result.State)
			if tc.want == "Unknown" {
				require.Nil(t, result.MissingUsageLogs)
				require.Nil(t, result.AmountMismatches)
			}
		})
	}
}

func TestOpsBillingReconciliationOperationalCoverageRequiresFreshCompleteScan(t *testing.T) {
	now := time.Now()
	old := now.Add(-4 * time.Minute)
	zero := int64(0)
	for _, tc := range []struct {
		name, state string
		checked     *time.Time
		available   bool
	}{
		{"complete", "Available", &now, true}, {"incomplete", "Unknown", &now, false}, {"stale", "Available", &old, false}, {"never", "Available", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &OpsService{opsRepo: &billingReconciliationRepoStub{snapshot: &OpsBillingReconciliation{CheckedAt: &now, OperationalState: tc.state, OperationalCheckedAt: tc.checked, FailedSettlements: &zero, CompensationBacklog: &zero, LedgerMismatches: &zero}}}
			result, err := svc.GetBillingReconciliation(context.Background())
			require.NoError(t, err)
			if tc.available {
				require.Equal(t, "Available", result.OperationalState)
				require.NotNil(t, result.LedgerMismatches)
			} else {
				require.Equal(t, "Unknown", result.OperationalState)
				require.Nil(t, result.FailedSettlements)
				require.Nil(t, result.CompensationBacklog)
				require.Nil(t, result.LedgerMismatches)
			}
		})
	}
}

func TestOpsBillingReconciliationRemotePodObservationGapIsUnknown(t *testing.T) {
	mr := miniredis.RunT(t)
	client := testutil.NewRedisClient(t, mr.Addr())
	a := &OpsMetricsCollector{redisClient: client, instanceID: "pod-a"}
	b := &OpsMetricsCollector{redisClient: client, instanceID: "pod-b"}
	now := time.Now()
	zero := int64(0)
	require.NoError(t, a.publishRuntimeSnapshot(context.Background(), &OpsSystemMetricsSnapshot{CreatedAt: now}))
	require.NoError(t, b.publishRuntimeSnapshot(context.Background(), &OpsSystemMetricsSnapshot{CreatedAt: now, BillingObservationUnpersisted: 4}))
	repo := &billingReconciliationRepoStub{snapshot: &OpsBillingReconciliation{CheckedAt: &now, OperationalCheckedAt: &now, OperationalState: "Available", LedgerMismatches: &zero, FailedSettlements: &zero, CompensationBacklog: &zero}}
	svc := &OpsService{opsRepo: repo, metricsCollector: a}
	result, err := svc.GetBillingReconciliation(context.Background())
	require.NoError(t, err)
	require.EqualValues(t, 4, result.ObservationUnpersisted)
	require.Equal(t, "Unknown", result.OperationalState)
	require.Nil(t, result.LedgerMismatches)
}

func TestOpsBillingReconciliationFreshnessMetadataAndFutureSnapshot(t *testing.T) {
	now := time.Now().UTC()
	future := now.Add(10 * time.Minute)
	zero := int64(0)
	for _, checked := range []*time.Time{&now, &future} {
		repo := &billingReconciliationRepoStub{snapshot: &OpsBillingReconciliation{CheckedAt: checked, MissingUsageLogs: &zero, AmountMismatches: &zero}}
		result, err := (&OpsService{opsRepo: repo}).GetBillingReconciliation(context.Background())
		require.NoError(t, err)
		raw, err := json.Marshal(result)
		require.NoError(t, err)
		var metadata map[string]any
		require.NoError(t, json.Unmarshal(raw, &metadata))
		require.NotEmpty(t, metadata["server_time"])
		require.EqualValues(t, 180, metadata["stale_after_seconds"])
		if checked == &future {
			require.Equal(t, "Unknown", result.State)
			require.Nil(t, result.MissingUsageLogs)
			require.Equal(t, "clock_skew", metadata["state_reason"])
		}
	}
}

func TestOpsBillingReconciliationHasIndependentSuccessHeartbeat(t *testing.T) {
	now := time.Now().UTC()
	old := now.Add(-4 * time.Minute)
	future := now.Add(10 * time.Minute)
	for _, tc := range []struct {
		name        string
		snapshot    *OpsBillingReconciliation
		err         error
		wantSuccess bool
	}{
		{"complete", &OpsBillingReconciliation{CheckedAt: &now, OperationalCheckedAt: &now, OperationalState: "Available"}, nil, true},
		{"failed", nil, errors.New("database unavailable with private details"), false},
		{"incomplete", &OpsBillingReconciliation{CheckedAt: &now, OperationalCheckedAt: &now, Truncated: true}, nil, true},
		{"coverage-gap", &OpsBillingReconciliation{CheckedAt: &now, OperationalCheckedAt: &now, OperationalState: "Unknown"}, nil, true},
		{"stale", &OpsBillingReconciliation{CheckedAt: &old, OperationalCheckedAt: &now, OperationalState: "Available"}, nil, false},
		{"future", &OpsBillingReconciliation{CheckedAt: &future, OperationalCheckedAt: &now, OperationalState: "Available"}, nil, false},
		{"recording-gap", &OpsBillingReconciliation{CheckedAt: &now, OperationalCheckedAt: &now, OperationalState: "Available", RecordingGaps: []OpsBillingRecordingGap{{MissedCount: 2, AcknowledgedCount: 1}}}, nil, true},
		{"no-snapshot", nil, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &billingReconciliationRepoStub{snapshot: tc.snapshot, err: tc.err}
			(&OpsMetricsCollector{opsRepo: repo}).reconcileBillingUsage()
			require.Len(t, repo.heartbeats, 1)
			heartbeat := repo.heartbeats[0]
			require.Equal(t, "ops_billing_reconciliation", heartbeat.JobName)
			require.NotNil(t, heartbeat.LastRunAt)
			if tc.wantSuccess {
				require.NotNil(t, heartbeat.LastSuccessAt)
				require.Nil(t, heartbeat.LastErrorAt)
				require.NotNil(t, heartbeat.LastResult)
				if tc.name == "recording-gap" {
					require.Contains(t, *heartbeat.LastResult, "recording_gap")
				}
			} else {
				require.Nil(t, heartbeat.LastSuccessAt)
				require.NotNil(t, heartbeat.LastErrorAt)
				require.NotNil(t, heartbeat.LastError)
				require.NotContains(t, *heartbeat.LastError, "private details")
			}
		})
	}
}

func TestOpsBillingReconciliationHeartbeatUsesActualSnapshotTime(t *testing.T) {
	now := time.Now().UTC()
	older := now.Add(-time.Minute)
	for _, reconciliationOlder := range []bool{true, false} {
		checked, operationalChecked := &now, &older
		if reconciliationOlder {
			checked, operationalChecked = &older, &now
		}
		repo := &billingReconciliationRepoStub{snapshot: &OpsBillingReconciliation{
			CheckedAt: checked, OperationalCheckedAt: operationalChecked, OperationalState: "Available",
		}}
		(&OpsMetricsCollector{opsRepo: repo}).reconcileBillingUsage()
		require.Len(t, repo.heartbeats, 1)
		require.NotNil(t, repo.heartbeats[0].LastSuccessAt)
		require.True(t, repo.heartbeats[0].LastSuccessAt.Equal(older), "a skipped overlapping check must not make old evidence newer")
	}
}

type billingRunnerRepoStub struct {
	billingReconciliationRepoStub
	run *OpsBillingReconciliationRun
}

func (r *billingRunnerRepoStub) RunBillingReconciliation(context.Context, time.Time) (*OpsBillingReconciliationRun, error) {
	return r.run, r.err
}

func TestOpsBillingRunnerSkipDoesNotRefreshSharedHeartbeat(t *testing.T) {
	for _, reason := range []string{"lock_held", "database_busy", "recently_completed"} {
		repo := &billingRunnerRepoStub{run: &OpsBillingReconciliationRun{Skipped: true, SkipReason: reason}}
		delay := (&OpsMetricsCollector{opsRepo: repo}).reconcileBillingUsage()
		require.Empty(t, repo.heartbeats)
		require.Equal(t, time.Second, delay)
	}
}

func TestOpsBillingRunnerTimeoutIsExecutionFailure(t *testing.T) {
	repo := &billingRunnerRepoStub{billingReconciliationRepoStub: billingReconciliationRepoStub{err: context.DeadlineExceeded}}
	(&OpsMetricsCollector{opsRepo: repo}).reconcileBillingUsage()
	require.Len(t, repo.heartbeats, 1)
	require.Nil(t, repo.heartbeats[0].LastSuccessAt)
	require.Contains(t, *repo.heartbeats[0].LastError, "database_timeout")
}
