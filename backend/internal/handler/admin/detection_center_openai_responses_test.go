package admin

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestProbeOpenAIResponsesStreaming(t *testing.T) {
	server, target := openAIResponsesTestTarget(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		require.Equal(t, true, body["stream"])
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"RESP_STREAM_OK\"}\n\n"+
			"event: response.completed\ndata: {\"type\":\"response.completed\"}\n\n")
	})
	defer server.Close()

	result := probeOpenAIResponsesStreaming(context.Background(), target, "gpt-test")

	require.Equal(t, "success", result.Status)
	require.Equal(t, "openai.responses_streaming", result.ID)
}

func TestProbeOpenAIResponsesTools(t *testing.T) {
	server, target := openAIResponsesTestTarget(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		require.NotEmpty(t, body["tools"])
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"output":[{"type":"function_call","name":"detection_probe","arguments":"{\"code\":\"TOOL_OK\"}"}],"status":"completed"}`)
	})
	defer server.Close()

	result := probeOpenAIResponsesTools(context.Background(), target, "gpt-test")

	require.Equal(t, "success", result.Status)
	require.Equal(t, "openai.responses_tools", result.ID)
}

func TestProbeOpenAIResponsesStructuredOutputsValidatesNegative(t *testing.T) {
	requests := 0
	server, target := openAIResponsesTestTarget(t, func(w http.ResponseWriter, r *http.Request) {
		requests++
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		w.Header().Set("Content-Type", "application/json")
		if requests == 1 {
			_, _ = io.WriteString(w, `{"output_text":"{\"probe\":\"SCHEMA_OK_RESPONSES\",\"count\":7}"}`)
			return
		}
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":{"message":"invalid text.format"}}`)
	})
	defer server.Close()

	result := probeOpenAIResponsesStructuredOutputs(context.Background(), target, "gpt-test")

	require.Equal(t, "success", result.Status)
	require.Equal(t, "openai.responses_structured_outputs", result.ID)
	require.Equal(t, 2, requests)
}

func TestProbeOpenAIResponsesReasoning(t *testing.T) {
	server, target := openAIResponsesTestTarget(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		require.Equal(t, map[string]any{"effort": "low"}, body["reasoning"])
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"output":[{"type":"reasoning","summary":[]},{"type":"message","content":[{"type":"output_text","text":"REASONING_OK"}]}],"usage":{"input_tokens":5,"output_tokens":4}}`)
	})
	defer server.Close()

	result := probeOpenAIResponsesReasoning(context.Background(), target, "o3-mini")

	require.Equal(t, "success", result.Status)
	require.Equal(t, "openai.responses_reasoning", result.ID)
}

func TestProbeOpenAIResponsesMarksMissingEndpointNotApplicable(t *testing.T) {
	server, target := openAIResponsesTestTarget(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	defer server.Close()

	result := probeOpenAIResponsesStreaming(context.Background(), target, "legacy-model")

	require.Equal(t, "not_applicable", result.Status)
	require.Equal(t, "openai.responses_streaming", result.ID)
}

func openAIResponsesTestTarget(t *testing.T, handler http.HandlerFunc) (*httptest.Server, *detectionTarget) {
	t.Helper()
	server := httptest.NewServer(handler)
	transport := testRedirectTransport(server)
	t.Cleanup(transport.CloseIdleConnections)
	return server, &detectionTarget{
		baseURL: "http://1.1.1.1",
		auth:    detectionAuthConfig{AuthType: detectionAuthAPIKey, APIKey: "test-openai-key"},
		apiKey:  "test-openai-key",
		client:  &http.Client{Transport: transport},
	}
}
