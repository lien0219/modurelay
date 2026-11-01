package dto

import (
	"encoding/json"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestUsageLogPerformanceVisibilityAndHistoricalFallback(t *testing.T) {
	t.Parallel()

	original, display, internal, output, header := 900, 0, 120, 800, 10
	duration, gatewayDuration := 1000, 1200
	source, upstreamSource := "fast_header", "bedrock_invocation_metrics"
	log := &service.UsageLog{
		FirstTokenMs: &original, DisplayFirstTokenMs: &display,
		UpstreamInternalTTFTMs: &internal, FirstOutputMs: &output, UpstreamHeaderMs: &header,
		TTFTDisplaySource: &source, UpstreamTTFTSource: &upstreamSource,
		DurationMs: &duration, GatewayDurationMs: &gatewayDuration,
	}

	for _, tc := range []struct {
		name  string
		value any
		admin bool
	}{
		{"user", UsageLogFromService(log), false},
		{"admin", UsageLogFromServiceAdmin(log), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := json.Marshal(tc.value)
			require.NoError(t, err)
			var values map[string]json.RawMessage
			require.NoError(t, json.Unmarshal(data, &values))
			require.JSONEq(t, "900", string(values["first_token_ms"]))
			require.JSONEq(t, "1000", string(values["duration_ms"]))
			require.JSONEq(t, "0", string(values["display_first_token_ms"]))
			for key, value := range map[string]string{
				"gateway_duration_ms":       "1200",
				"upstream_internal_ttft_ms": "120", "first_output_ms": "800", "upstream_header_ms": "10",
				"ttft_display_source": `"fast_header"`, "upstream_ttft_source": `"bedrock_invocation_metrics"`,
			} {
				if tc.admin {
					require.JSONEq(t, value, string(values[key]), key)
				} else {
					require.NotContains(t, values, key)
				}
			}
		})
	}

	historical := &service.UsageLog{FirstTokenMs: &original, DurationMs: &duration}
	for _, value := range []any{UsageLogFromService(historical), UsageLogFromServiceAdmin(historical)} {
		data, err := json.Marshal(value)
		require.NoError(t, err)
		require.Contains(t, string(data), `"display_first_token_ms":900`)
	}
	require.Nil(t, historical.DisplayFirstTokenMs, "presentation must not backfill historical data")
	adminHistoricalJSON, err := json.Marshal(UsageLogFromServiceAdmin(historical))
	require.NoError(t, err)
	require.Contains(t, string(adminHistoricalJSON), `"gateway_duration_ms":1000`)
	require.Nil(t, historical.GatewayDurationMs, "presentation must not backfill historical duration")
	data, err := json.Marshal(UsageLogFromService(&service.UsageLog{}))
	require.NoError(t, err)
	require.Contains(t, string(data), `"display_first_token_ms":null`)
}
