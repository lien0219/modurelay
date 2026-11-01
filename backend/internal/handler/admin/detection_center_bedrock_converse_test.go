package admin

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestProbeBedrockConverseBasic(t *testing.T) {
	server, target := bedrockConverseTestTarget(t, `{"output":{"message":{"role":"assistant","content":[{"text":"CONVERSE_OK"}]},"stopReason":"end_turn"},"usage":{"inputTokens":8,"outputTokens":3,"totalTokens":11}}`)
	defer server.Close()

	result := probeBedrockConverseBasic(context.Background(), target, "anthropic.claude-test-v1")

	require.Equal(t, "success", result.Status)
	require.Equal(t, "bedrock_runtime.converse", result.ID)
	require.Contains(t, result.Evidence[0].Actual, "CONVERSE_OK")
}

func TestProbeBedrockConverseStreaming(t *testing.T) {
	stream := "event: contentBlockDelta\ndata: {\"contentBlockDelta\":{\"delta\":{\"text\":\"STREAM_OK\"}}}\n\n" +
		"event: contentBlockStop\ndata: {\"contentBlockStop\":{}}\n\n" +
		"event: messageStop\ndata: {\"messageStop\":{\"stopReason\":\"end_turn\"}}\n\n"
	server, target := bedrockConverseTestTarget(t, stream)
	server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.amazon.eventstream")
		_, _ = io.WriteString(w, stream)
	})
	defer server.Close()

	result := probeBedrockConverseStreaming(context.Background(), target, "anthropic.claude-test-v1")

	require.Equal(t, "success", result.Status)
	require.Equal(t, "bedrock_runtime.converse_stream", result.ID)
}

func TestProbeBedrockConverseTools(t *testing.T) {
	server, target := bedrockConverseTestTarget(t, `{"output":{"message":{"content":[{"toolUse":{"toolUseId":"toolu-test","name":"sum_numbers","input":{"a":17,"b":25}}}]}},"stopReason":"tool_use"}`)
	defer server.Close()

	result := probeBedrockConverseTools(context.Background(), target, "anthropic.claude-test-v1")

	require.Equal(t, "success", result.Status)
	require.Equal(t, "bedrock_runtime.converse_tools", result.ID)
}

func bedrockConverseTestTarget(t *testing.T, response string) (*httptest.Server, *detectionTarget) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		var request map[string]any
		require.NoError(t, json.Unmarshal(body, &request))
		require.NotEmpty(t, request["messages"])
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, response)
	}))
	transport := testRedirectTransport(server)
	t.Cleanup(transport.CloseIdleConnections)
	target := &detectionTarget{
		baseURL: "http://1.1.1.1",
		auth: detectionAuthConfig{
			AuthType:           detectionAuthAWSSigV4,
			AWSRegion:          "us-east-1",
			BedrockModelID:     "anthropic.claude-test-v1",
			AWSAccessKeyID:     "access",
			AWSSecretAccessKey: "secret",
		},
		client: &http.Client{Transport: transport},
	}
	return server, target
}

func testRedirectTransport(server *httptest.Server) *http.Transport {
	return &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
	}}
}
