package admin

import (
	"encoding/json"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestScopedAdminUsageIncludesPerformanceDiagnostics(t *testing.T) {
	original, display, internal, output, header := 900, 0, 120, 800, 10
	duration, gatewayDuration := 1000, 1200
	source, upstreamSource := "fast_header", "bedrock_invocation_metrics"
	response := scopedAdminUsageLogResponse(&service.UsageLog{
		FirstTokenMs: &original, DisplayFirstTokenMs: &display,
		UpstreamInternalTTFTMs: &internal, FirstOutputMs: &output, UpstreamHeaderMs: &header,
		TTFTDisplaySource: &source, UpstreamTTFTSource: &upstreamSource,
		DurationMs: &duration, GatewayDurationMs: &gatewayDuration,
		APIKey: &service.APIKey{Key: "private-test-key"},
	})
	data, err := json.Marshal(response)
	require.NoError(t, err)
	for _, field := range []string{`"first_token_ms":900`, `"display_first_token_ms":0`, `"upstream_internal_ttft_ms":120`, `"first_output_ms":800`, `"upstream_header_ms":10`, `"duration_ms":1000`, `"gateway_duration_ms":1200`, `"ttft_display_source":"fast_header"`, `"upstream_ttft_source":"bedrock_invocation_metrics"`} {
		require.Contains(t, string(data), field)
	}
	require.NotContains(t, string(data), "private-test-key")
}
