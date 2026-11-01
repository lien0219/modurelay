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

func TestDetectProtocolForModelIncludesBedrockRuntimeForAWSAuth(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/model/anthropic.claude-test-v1/invoke", r.URL.Path)
		require.Equal(t, "bedrock-key", r.Header.Get("x-api-key"))
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		var request map[string]any
		require.NoError(t, json.Unmarshal(body, &request))
		require.NotEmpty(t, request["messages"])
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"content":[{"type":"text","text":"PROTOCOL_OK"}],"stop_reason":"end_turn"}`)
	}))
	t.Cleanup(server.Close)
	transport := &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
	}}
	t.Cleanup(transport.CloseIdleConnections)
	target := &detectionTarget{
		baseURL: "http://1.1.1.1",
		auth: detectionAuthConfig{
			AuthType:       detectionAuthBedrockKey,
			APIKey:         "bedrock-key",
			AWSRegion:      "us-east-1",
			BedrockModelID: "anthropic.claude-test-v1",
		},
		apiKey: "bedrock-key",
		client: &http.Client{Transport: transport},
	}

	protocol, result := detectProtocolForModel(context.Background(), target, "anthropic.claude-test-v1")

	require.Equal(t, detectionProtocolBedrockRuntime, protocol)
	require.Equal(t, "success", result.Status)
}
