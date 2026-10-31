package detection

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestBuildReportRedactsBaseURLCredentialsAndComputesDigest(t *testing.T) {
	report := BuildReport(RunRequest{
		BaseURL:   "https://user:password@example.com/v1?api_key=secret",
		Protocol:  ProtocolOpenAI,
		Model:     "gpt-test",
		Mode:      "standard",
		StartedAt: time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC),
	}, []ProbeResult{{ID: "basic", Status: ProbeSuccess}}, SourceConclusion{Level: SourceUnableToConfirm, Summary: "unknown"}, 0.01)

	require.Equal(t, "https://example.com/v1", report.BaseURL)
	require.NotEmpty(t, report.IntegritySHA256)
	require.NotContains(t, report.BaseURL, "password")
	require.NotContains(t, report.BaseURL, "api_key")
	require.Equal(t, 1, report.Summary.Success)
}

func TestVerifyReportIntegrityRejectsMutation(t *testing.T) {
	report := BuildReport(RunRequest{BaseURL: "https://example.com", Protocol: ProtocolAnthropic, Model: "claude-test", Mode: "standard"}, nil, SourceConclusion{Level: SourceUnableToConfirm}, 0)
	require.NoError(t, VerifyReportIntegrity(report))
	report.Model = "changed"
	require.Error(t, VerifyReportIntegrity(report))
}

func TestExportReportDoesNotContainSecrets(t *testing.T) {
	report := BuildReport(RunRequest{BaseURL: "https://example.com", APIKey: "secret-key", Protocol: ProtocolOpenAI, Model: "gpt-test", Mode: "standard"}, []ProbeResult{{ID: "basic", Status: ProbeSuccess, Summary: "Bearer secret-key"}}, SourceConclusion{Level: SourceUnableToConfirm}, 0)
	for _, format := range []string{"json", "csv", "md", "pdf"} {
		_, _, body, err := ExportReport(report, format)
		require.NoError(t, err)
		require.NotContains(t, strings.ToLower(string(body)), "secret-key", format)
		require.NotContains(t, strings.ToLower(string(body)), "bearer", format)
	}
}
