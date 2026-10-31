package detection

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestExportReportFormatsAndContentTypes(t *testing.T) {
	report := BuildReport(RunRequest{BaseURL: "https://example.com", Protocol: ProtocolOpenAI, Model: "gpt-test", Mode: "standard"}, []ProbeResult{{ID: "basic", Status: ProbeSuccess, Summary: "ok"}}, SourceConclusion{Level: SourceCompatibleUnverified}, 0)

	tests := []struct {
		format      string
		contentType string
		prefix      string
	}{
		{"json", "application/json", "{"},
		{"csv", "text/csv; charset=utf-8", "\xEF\xBB\xBF"},
		{"md", "text/markdown; charset=utf-8", "# ModuRelay"},
		{"pdf", "application/pdf", "%PDF-1.4"},
	}
	for _, tt := range tests {
		contentType, _, body, err := ExportReport(report, tt.format)
		require.NoError(t, err, tt.format)
		require.Equal(t, tt.contentType, contentType, tt.format)
		require.True(t, len(body) >= len(tt.prefix))
		require.Equal(t, tt.prefix, string(body[:len(tt.prefix)]), tt.format)
		if tt.format == "pdf" {
			require.Contains(t, string(body), "Rule version")
			require.Contains(t, string(body), "Base URL")
			require.Contains(t, string(body), "Summary")
		}
	}
}
