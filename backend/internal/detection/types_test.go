package detection

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSummarizeProbeResultsKeepsUnknownStatesSeparate(t *testing.T) {
	got := Summarize([]ProbeResult{
		{Status: ProbeSuccess},
		{Status: ProbeFailed},
		{Status: ProbePartial},
		{Status: ProbeInconclusive},
		{Status: ProbeNotApplicable},
		{Status: ProbeUnavailable},
	})

	require.Equal(t, ReportSummary{
		Total:         6,
		Success:       1,
		Failed:        1,
		Partial:       1,
		Inconclusive:  1,
		NotApplicable: 1,
		Unavailable:   1,
	}, got)
}
