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

func TestProbeAnthropicThinkingSignatureRoundTripAndTamper(t *testing.T) {
	var requests []map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		var request map[string]any
		require.NoError(t, json.Unmarshal(body, &request))
		requests = append(requests, request)

		w.Header().Set("Content-Type", "application/json")
		switch len(requests) {
		case 1:
			_, _ = io.WriteString(w, `{"content":[{"type":"thinking","thinking":"opaque reasoning","signature":"opaque-signature-1"},{"type":"text","text":"FIRST_OK"}],"stop_reason":"end_turn"}`)
		case 2:
			_, _ = io.WriteString(w, `{"content":[{"type":"text","text":"SIGNATURE_ROUNDTRIP_OK"}],"stop_reason":"end_turn"}`)
		case 3:
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":{"type":"invalid_request_error","message":"invalid thinking signature"}}`)
		default:
			t.Fatalf("unexpected request count: %d", len(requests))
		}
	}))
	t.Cleanup(server.Close)
	target := anthropicTestTarget(t, server)

	result := probeAnthropicThinkingSignature(context.Background(), target, "claude-test")

	require.Equal(t, "success", result.Status)
	require.Equal(t, "anthropic.thinking_signature", result.ID)
	require.Len(t, requests, 3)
	validMessages := sliceValue(requests[1]["messages"])
	require.Len(t, validMessages, 3)
	validAssistant := mapValue(validMessages[1])
	require.Equal(t, "assistant", validAssistant["role"])
	validContent := sliceValue(validAssistant["content"])
	require.Equal(t, "opaque-signature-1", stringValue(mapValue(validContent[0])["signature"]))

	tamperedMessages := sliceValue(requests[2]["messages"])
	tamperedAssistant := mapValue(tamperedMessages[1])
	tamperedContent := sliceValue(tamperedAssistant["content"])
	require.NotEqual(t, "opaque-signature-1", stringValue(mapValue(tamperedContent[0])["signature"]))
	require.Equal(t, "success", result.Status)
}

func TestProbeAnthropicThinkingSignatureStreamRequiresSignatureDelta(t *testing.T) {
	stream := "event: message_start\ndata: {\"type\":\"message_start\"}\n\n" +
		"event: content_block_start\ndata: {\"type\":\"content_block_start\",\"content_block\":{\"type\":\"thinking\"}}\n\n" +
		"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"thinking_delta\",\"thinking\":\"opaque reasoning\"}}\n\n" +
		"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"signature_delta\",\"signature\":\"stream-signature-1\"}}\n\n" +
		"event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, stream)
	}))
	t.Cleanup(server.Close)
	target := anthropicTestTarget(t, server)

	result := probeAnthropicThinkingSignatureStream(context.Background(), target, "claude-test")

	require.Equal(t, "success", result.Status)
	require.Equal(t, "anthropic.thinking_signature_stream", result.ID)
	require.Contains(t, result.Evidence[0].Actual, "signature_delta")
}

func anthropicTestTarget(t *testing.T, server *httptest.Server) *detectionTarget {
	t.Helper()
	transport := &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
	}}
	t.Cleanup(transport.CloseIdleConnections)
	return &detectionTarget{
		baseURL: "http://1.1.1.1",
		apiKey:  "test-anthropic-key",
		auth:    detectionAuthConfig{APIKey: "test-anthropic-key", AuthType: detectionAuthAPIKey},
		client:  &http.Client{Transport: transport},
	}
}
