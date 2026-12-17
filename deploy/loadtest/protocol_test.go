package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestSemanticEventsExcludeMetadataAndReasoning(t *testing.T) {
	cases := []struct {
		name, data       string
		output, terminal bool
		code             string
	}{
		{"role", `{"choices":[{"delta":{"role":"assistant","content":""}}]}`, false, false, ""},
		{"reasoning", `{"choices":[{"delta":{"reasoning_content":"hidden"}}]}`, false, false, ""},
		{"response-reasoning", `{"type":"response.reasoning_text.delta","delta":"hidden"}`, false, false, ""},
		{"created", `{"type":"response.created","response":{"status":"in_progress"}}`, false, false, ""},
		{"text", `{"choices":[{"delta":{"content":"OK"}}]}`, true, false, ""},
		{"legacy", `{"choices":[{"text":"OK"}]}`, true, false, ""},
		{"responses", `{"type":"response.output_text.delta","delta":"OK"}`, true, false, ""},
		{"tool", `{"choices":[{"delta":{"tool_calls":[{"function":{"name":"search","arguments":"{"}}]}}]}`, true, false, ""},
		{"tool-name-only", `{"choices":[{"delta":{"tool_calls":[{"function":{"name":"search"}}]}}]}`, false, false, ""},
		{"error", `{"error":{"message":"key-must-not-be-output"}}`, false, false, "upstream_error"},
		{"response-error", `{"type":"response.completed","response":{"status":"failed"}}`, false, false, "upstream_error"},
		{"finish", `{"choices":[{"delta":{},"finish_reason":"stop"}]}`, false, true, ""},
		{"done", `[DONE]`, false, true, ""},
		{"invalid", `not json`, false, false, "invalid_sse_json"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o, terminal, code := streamEvent([]byte(tc.data), "")
			if o != tc.output || terminal != tc.terminal || code != tc.code {
				t.Fatalf("got output=%v terminal=%v code=%s", o, terminal, code)
			}
		})
	}
}

func TestSSECompletenessBoundsAndErrors(t *testing.T) {
	for _, tc := range []struct {
		name, body, code string
		outputs          int
	}{
		{"complete", ": keepalive\n\ndata: {\"choices\":[{\"delta\":{\"content\":\"OK\"}}]}\n\ndata: [DONE]\n\n", "", 1},
		{"multiline", "data: {\"choices\":\ndata: [{\"delta\":{\"content\":\"OK\"}}]}\n\ndata: [DONE]\n\n", "", 1},
		{"no-output", "data: [DONE]\n\n", "no_output", 0},
		{"non-json-keepalive", "event: ping\ndata: ping\n\nevent: metadata\ndata: info\n\ndata: keepalive\n\ndata: [DONE]\n\n", "no_output", 0},
		{"truncated", "data: {\"choices\":[{\"text\":\"OK\"}]}\n\n", "incomplete_stream", 1},
		{"unterminated", "data: {\"choices\":[{\"text\":\"OK\"}]}\n", "no_output", 0},
		{"error-after-output", "data: {\"choices\":[{\"text\":\"OK\"}]}\n\ndata: {\"error\":{\"message\":\"secret\"}}\n\n", "upstream_error", 1},
		{"oversized", "data: " + strings.Repeat("x", 8192) + "\n\n", "stream_read_error", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			outputs := 0
			code := readSSE(strings.NewReader(tc.body), 4096, func() { outputs++ })
			if code != tc.code || outputs != tc.outputs {
				t.Fatalf("got code=%s outputs=%d", code, outputs)
			}
		})
	}
}

func TestNonstreamRequiresSemanticOutputAndValidJSON(t *testing.T) {
	for _, tc := range []struct{ data, code string }{
		{`{"choices":[{"message":{"content":"OK"}}]}`, ""},
		{`{"choices":[{"text":"OK"}]}`, ""},
		{`{"output":[{"type":"message","content":[{"type":"output_text","text":"OK"}]}]}`, ""},
		{`{"choices":[{"message":{"reasoning_content":"hidden"}}]}`, "no_output"},
		{`{"error":{"message":"secret"}}`, "upstream_error"},
		{`{"status":"incomplete","output_text":"partial"}`, "upstream_error"},
		{`{}`, "no_output"}, {`null`, "invalid_json"}, {`<html>oops</html>`, "invalid_json"},
	} {
		if got := nonstreamOutput([]byte(tc.data)); got != tc.code {
			t.Errorf("code=%s want=%s", got, tc.code)
		}
	}
}

func testConfig(base string) Config {
	c := Config{BaseURL: base, Endpoint: "/v1/chat/completions", Model: "synthetic-model", Stream: true,
		Concurrency: 4, Requests: 8, Shards: 1, MaxLocalConcurrency: 128, Timeout: time.Second,
		MaxResponseBytes: 1 << 20, MaxEventBytes: 64 << 10, EnvironmentLabel: "unit-test"}
	if err := validate(&c); err != nil {
		panic(err)
	}
	return c
}

// Deliver the frames through an in-memory pipe so the virtual clock advances
// between observable reads. With a real socket a busy client can first read
// a heartbeat long after the server flushed it, collapsing the measured gap.
type sseTimingTransport struct{}

func (sseTimingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	time.Sleep(5 * time.Millisecond) // only headers can be observed after this
	reader, writer := io.Pipe()
	go func() {
		defer writer.Close()
		if _, err := io.WriteString(writer, ": keepalive\n\n"); err != nil {
			return
		}
		time.Sleep(75 * time.Millisecond)
		if _, err := io.WriteString(writer, "data: {\"choices\":[{\"delta\":{\"content\":\"OK\"}}]}\n\n"); err != nil {
			return
		}
		time.Sleep(25 * time.Millisecond)
		_, _ = io.WriteString(writer, "data: [DONE]\n\n")
	}()
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: reader}, nil
}

func TestFirstSemanticOutputIsLaterThanHeadersAndKeepalive(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := testConfig("http://sse.example.test")
		client := &http.Client{Transport: sseTimingTransport{}}
		payload, err := makePayload(c, "", 32)
		if err != nil {
			t.Fatal(err)
		}
		o := request(context.Background(), client, c, payload, "fixture", "delayed", 1)
		if o.Code != "" || !o.HasSemantic || !o.HasBody || !o.HasHeaders || o.TerminalAt.IsZero() {
			t.Fatalf("observation incomplete: %+v", o)
		}
		if o.Headers != 5*time.Millisecond || o.FirstBody != o.Headers ||
			o.SemanticTTFT-o.FirstBody != 75*time.Millisecond || o.Latency-o.SemanticTTFT != 25*time.Millisecond {
			t.Fatalf("headers=%v body=%v semantic=%v latency=%v", o.Headers, o.FirstBody, o.SemanticTTFT, o.Latency)
		}
	})
}

func TestAuthenticationHTTP200ErrorsAndNoRedirectCredentialLeak(t *testing.T) {
	redirectTargetHit := false
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { redirectTargetHit = true }))
	defer target.Close()
	for _, scenario := range []struct {
		name   string
		status int
		body   string
	}{
		{"unauthorized", 401, "secret-error-body"}, {"error-in-200", 200, `{"error":{"message":"secret-error-body"}}`}, {"redirect", 302, ""},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer fixture" {
					t.Error("missing authentication")
				}
				w.Header().Set("Location", target.URL)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(scenario.status)
				fmt.Fprint(w, scenario.body)
			}))
			defer server.Close()
			c := testConfig(server.URL)
			c.Stream = false
			r := runLoad(context.Background(), c, []byte(`{}`), []string{"fixture"}, "", "errors", "synthetic_local", nil)
			if r.Summary.Failed != c.Requests || r.Summary.Succeeded != 0 {
				t.Fatalf("bad error accounting %+v", r.Summary)
			}
		})
	}
	if redirectTargetHit {
		t.Fatal("credentials must not be sent to redirect target")
	}
}
