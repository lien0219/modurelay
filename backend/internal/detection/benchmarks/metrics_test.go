package benchmarks

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestComputeMetricsCountsAbstainedPositiveAsRecallMiss(t *testing.T) {
	metrics := ComputeMetrics([]Case{
		{ID: "official", Actual: true, Predicted: true},
		{ID: "proxy", Actual: false, Predicted: false},
		{ID: "unknown", Actual: true, Abstained: true},
	})

	require.Equal(t, 3, metrics.Total)
	require.Equal(t, 2, metrics.Decided)
	require.Equal(t, 1, metrics.AbstainedPositive)
	require.Equal(t, 1, metrics.TruePositive)
	require.Equal(t, 0, metrics.FalsePositive)
	require.Equal(t, 1, metrics.TrueNegative)
	require.Equal(t, 0.5, metrics.Recall)
	require.InDelta(t, 2.0/3.0, metrics.Coverage, 0.000001)
	require.InDelta(t, 1.0/3.0, metrics.AbstentionRate, 0.000001)
}

func TestComputeMetricsTracksFalseSourceClaims(t *testing.T) {
	metrics := ComputeMetrics([]Case{
		{ID: "official", Actual: true, Predicted: true},
		{ID: "spoof", Actual: false, Predicted: true},
		{ID: "safe", Actual: false, Predicted: false},
	})

	require.Equal(t, 1, metrics.FalsePositive)
	require.Equal(t, 0.5, metrics.Precision)
	require.Equal(t, 0.5, metrics.FalsePositiveRate)
}
