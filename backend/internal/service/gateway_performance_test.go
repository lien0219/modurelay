package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"github.com/stretchr/testify/require"
)

func TestGatewayPerformancePreservesOriginalAndSnapshotsDisplay(t *testing.T) {
	for _, fast := range []bool{false, true} {
		for _, mode := range []string{OpenAITTFTModeSemantic, OpenAITTFTModeVisible} {
			t.Run(mode+"/fast="+map[bool]string{false: "off", true: "on"}[fast], func(t *testing.T) {
				start := time.Now().Add(-20 * time.Second)
				p := NewGatewayPerformance(start, fast)
				attempt := p.beginAttempt()
				if fast {
					p.responseWait.wroteRequest(httptrace.WroteRequestInfo{}, start.Add(2*time.Second))
					p.responseWait.firstResponseByte(start.Add(2250 * time.Millisecond))
				}
				p.observeHeaders(attempt, &http.Response{StatusCode: 200}, nil, start.Add(2350*time.Millisecond))
				p.ObserveFlush(start.Add(15180 * time.Millisecond))
				ctx := WithGatewayPerformance(context.Background(), p)
				frozen := FreezeGatewayPerformanceContext(ctx)
				ctx = CopyGatewayPerformanceUsageContext(frozen, context.Background())
				raw := 15200
				if mode == OpenAITTFTModeSemantic {
					raw = 3000
				}
				rawDuration := 18000
				usage := &UsageLog{Stream: true, FirstTokenMs: &raw, DurationMs: &rawDuration}
				applyGatewayPerformanceToUsageLog(ctx, usage, nil, nil)
				require.Equal(t, raw, *usage.FirstTokenMs)
				require.Equal(t, 15180, *usage.FirstOutputMs)
				require.Equal(t, 2350, *usage.UpstreamHeaderMs)
				require.Nil(t, usage.UpstreamInternalTTFTMs)
				require.Equal(t, rawDuration, *usage.DurationMs, "original duration feeds existing monitoring and user health")
				require.NotNil(t, usage.GatewayDurationMs)
				require.GreaterOrEqual(t, *usage.GatewayDurationMs, 20000)
				if fast {
					require.Equal(t, 250, *usage.DisplayFirstTokenMs)
					require.Equal(t, "fast_first_byte", *usage.TTFTDisplaySource)
				} else {
					require.Equal(t, raw, *usage.DisplayFirstTokenMs)
					require.Equal(t, "original", *usage.TTFTDisplaySource)
				}
				// Subsequent attempt observations cannot mutate an already queued usage snapshot.
				p.beginAttempt()
				other := &UsageLog{Stream: true, FirstTokenMs: &raw, DurationMs: &rawDuration}
				applyGatewayPerformanceToUsageLog(ctx, other, nil, nil)
				require.Equal(t, usage.DisplayFirstTokenMs, other.DisplayFirstTokenMs)
				require.Equal(t, usage.DurationMs, other.DurationMs)
				require.Equal(t, usage.GatewayDurationMs, other.GatewayDurationMs)
			})
		}
	}
}

func TestGatewayPerformanceFinalAttemptAndFallbacks(t *testing.T) {
	for _, code := range []int{101, 429, 500, 503} {
		t.Run(http.StatusText(code), func(t *testing.T) {
			start := time.Now().Add(-time.Second)
			p := NewGatewayPerformance(start, true)
			first := p.beginAttempt()
			p.observeHeaders(first, &http.Response{StatusCode: code}, nil, start.Add(10*time.Millisecond))
			require.Nil(t, p.snapshot(start.Add(time.Second)).headerMs)
			second := p.beginAttempt()
			p.observeHeaders(second, &http.Response{StatusCode: 200}, nil, start.Add(500*time.Millisecond))
			p.observeHeaders(first, &http.Response{StatusCode: 200}, nil, start.Add(20*time.Millisecond))
			require.Equal(t, 500, *p.snapshot(start.Add(time.Second)).headerMs)
			p.beginAttempt()
			require.Nil(t, p.snapshot(start.Add(time.Second)).headerMs, "a failed later attempt must clear an earlier 200 candidate")
		})
	}
	for _, tc := range []struct {
		name                       string
		stream, ws, header, output bool
	}{
		{"no-header", true, false, false, true},
		{"no-output", true, false, true, false},
		{"websocket", true, true, true, true},
		{"nonstreaming", false, false, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			start := time.Now().Add(-time.Second)
			p := NewGatewayPerformance(start, true)
			if tc.header {
				p.observeHeaders(p.beginAttempt(), &http.Response{StatusCode: 200}, nil, start.Add(50*time.Millisecond))
			}
			if tc.output {
				p.ObserveFlush(start.Add(100 * time.Millisecond))
			}
			raw := 200
			usage := &UsageLog{Stream: tc.stream, OpenAIWSMode: tc.ws, FirstTokenMs: &raw}
			applyGatewayPerformanceToUsageLog(WithGatewayPerformance(context.Background(), p), usage, nil, nil)
			require.Equal(t, raw, *usage.DisplayFirstTokenMs)
			require.Equal(t, "original_fallback", *usage.TTFTDisplaySource)
			if !tc.stream || tc.ws {
				require.Nil(t, usage.FirstOutputMs)
				require.Nil(t, usage.UpstreamHeaderMs)
			}
		})
	}
}

func TestGatewayPerformanceConcurrentIsolation(t *testing.T) {
	var wg sync.WaitGroup
	for n := 0; n < 32; n++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			start := time.Now()
			p := NewGatewayPerformance(start, n%2 == 0)
			p.observeHeaders(p.beginAttempt(), &http.Response{StatusCode: 200}, nil, start.Add(time.Duration(n)*time.Millisecond))
			p.ObserveFlush(start.Add(time.Second))
			for i := 0; i < 10; i++ {
				require.Equal(t, n, *p.snapshot(start.Add(2 * time.Second)).headerMs)
			}
		}(n)
	}
	wg.Wait()
}

func TestGatewayPerformanceOutputPredicates(t *testing.T) {
	for _, payload := range []string{
		`{"type":"response.created"}`, `{"type":"response.in_progress"}`,
		`{"type":"response.output_item.added","item":{"type":"message","content":[]}}`,
		`{"type":"ping"}`, `{"type":"message_start","message":{"content":[]}}`,
		`{"choices":[{"delta":{"role":"assistant"}}]}`, `{"usage":{"output_tokens":2}}`,
		`{"type":"error","message":"failed"}`, `{"candidates":[{"content":{"parts":[]}}]}`, `[DONE]`,
		`{"type":"keepalive.delta","delta":"heartbeat"}`, `{"type":"response.output_text.delta","delta":12}`,
	} {
		require.False(t, GatewayStreamPayloadHasOutput("", []byte(payload)), payload)
	}
	for _, payload := range []string{
		`{"type":"response.output_text.delta","delta":" "}`,
		`{"type":"response.function_call_arguments.delta","delta":"{"}`,
		`{"type":"response.output_item.added","item":{"type":"function_call","name":"lookup"}}`,
		`{"type":"content_block_start","content_block":{"type":"tool_use","name":"lookup"}}`,
		`{"type":"content_block_delta","delta":{"type":"thinking_delta","thinking":"think"}}`,
		`{"choices":[{"delta":{"content":"hello"}}]}`,
		`{"choices":[{"delta":{"tool_calls":[{"function":{"name":"lookup"}}]}}]}`,
		`{"candidates":[{"content":{"parts":[{"text":"hello"}]}}]}`,
		`{"response":{"candidates":[{"content":{"parts":[{"functionCall":{"name":"lookup"}}]}}]}}`,
	} {
		require.True(t, GatewayStreamPayloadHasOutput("", []byte(payload)), payload)
	}
}

type gatewayPerformanceTestUpstream struct {
	fn func(*http.Request) (*http.Response, error)
}

func (s gatewayPerformanceTestUpstream) Do(r *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	return s.fn(r)
}
func (s gatewayPerformanceTestUpstream) DoWithTLS(r *http.Request, _ string, _ int64, _ int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	return s.fn(r)
}

func TestGatewayPerformanceHTTPUpstreamAllProtocolPaths(t *testing.T) {
	for _, path := range []string{"/v1/responses", "/v1/chat/completions", "/v1/messages", "/openai/deployments/gpt/chat/completions", "/model/claude/invoke-with-response-stream", "/v1beta/models/gemini:streamGenerateContent", "/v1internal:streamGenerateContent"} {
		for _, tls := range []bool{false, true} {
			t.Run(path+map[bool]string{false: "/http", true: "/tls"}[tls], func(t *testing.T) {
				p := NewGatewayPerformance(time.Now().Add(-time.Second), true)
				ctx := WithGatewayPerformance(context.Background(), p)
				req, err := http.NewRequestWithContext(ctx, "POST", "https://example.test"+path, nil)
				require.NoError(t, err)
				upstream := instrumentGatewayHTTPUpstream(gatewayPerformanceTestUpstream{fn: func(r *http.Request) (*http.Response, error) {
					require.Equal(t, req.Method, r.Method)
					require.Same(t, req.URL, r.URL)
					require.Equal(t, req.Header, r.Header)
					require.Equal(t, req.Body, r.Body, "instrumentation cannot change request/signature/body")
					trace := httptrace.ContextClientTrace(r.Context())
					require.NotNil(t, trace)
					trace.WroteRequest(httptrace.WroteRequestInfo{})
					trace.GotFirstResponseByte()
					return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("unchanged"))}, nil
				}})
				var resp *http.Response
				if tls {
					resp, err = upstream.DoWithTLS(req, "", 1, 1, nil)
				} else {
					resp, err = upstream.Do(req, "", 1, 1)
				}
				require.NoError(t, err)
				body, err := io.ReadAll(resp.Body)
				require.NoError(t, err)
				require.Equal(t, "unchanged", string(body))
				require.NotNil(t, p.snapshot(time.Now()).headerMs)
				require.NotNil(t, p.snapshot(time.Now()).responseWaitMs)
			})
		}
	}
}

func TestGatewayPerformanceUpstreamTimeoutClearsHeader(t *testing.T) {
	p := NewGatewayPerformance(time.Now(), true)
	ctx := WithGatewayPerformance(context.Background(), p)
	req, _ := http.NewRequestWithContext(ctx, "POST", "https://example.test/v1/responses", nil)
	p.observeHeaders(p.beginAttempt(), &http.Response{StatusCode: 200}, nil, time.Now())
	upstream := instrumentGatewayHTTPUpstream(gatewayPerformanceTestUpstream{fn: func(*http.Request) (*http.Response, error) { return nil, context.DeadlineExceeded }})
	_, err := upstream.Do(req, "", 1, 1)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.Nil(t, p.snapshot(time.Now()).headerMs)
}

func TestGatewayPerformancePluginFailureClearsPreviousAttempt(t *testing.T) {
	p := NewGatewayPerformance(time.Now().Add(-time.Second), true)
	p.observeHeaders(p.beginAttempt(), &http.Response{StatusCode: http.StatusOK}, nil, time.Now())
	manager := &PluginManager{}
	manager.route.Store(&pluginRoute{pluginID: 1, rolloutPercent: 100, unavailable: "test unavailable"})
	svc := &OpenAIGatewayService{pluginManager: manager}
	req, err := http.NewRequestWithContext(WithGatewayPerformance(context.Background(), p), http.MethodPost, "https://example.test/v1/responses", nil)
	require.NoError(t, err)
	resp, err := svc.doOpenAIUpstream(req, "", &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeOAuth})
	require.Error(t, err)
	require.Nil(t, resp)
	require.Nil(t, p.snapshot(time.Now()).headerMs, "a failed plugin attempt must not reuse a prior upstream's headers")
}

func TestGatewayPerformanceRealHTTPHeadersArriveBeforeDelayedBody(t *testing.T) {
	for _, headerDelay := range []time.Duration{0, 30 * time.Millisecond} {
		t.Run(headerDelay.String(), func(t *testing.T) {
			allowBody := make(chan struct{})
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if headerDelay > 0 {
					time.Sleep(headerDelay)
				}
				w.Header().Set("Content-Type", "text/event-stream")
				w.WriteHeader(200)
				if err := http.NewResponseController(w).Flush(); err != nil {
					t.Errorf("flush upstream headers: %v", err)
				}
				<-allowBody
				_, _ = io.WriteString(w, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"hello\"}\n\n")
			}))
			defer server.Close()
			// Includes work before this final attempt (authentication/queue/failover).
			p := NewGatewayPerformance(time.Now().Add(-200*time.Millisecond), true)
			ctx, cancel := context.WithTimeout(WithGatewayPerformance(context.Background(), p), time.Second)
			defer cancel()
			req, err := http.NewRequestWithContext(ctx, "POST", server.URL+"/v1/responses", nil)
			require.NoError(t, err)
			upstream := instrumentGatewayHTTPUpstream(gatewayPerformanceTestUpstream{fn: server.Client().Do})
			resp, err := upstream.Do(req, "", 1, 1)
			// Always release the HTTP handler even if a subsequent assertion fails.
			close(allowBody)
			require.NoError(t, err)
			defer func() { _ = resp.Body.Close() }()
			snapshot := p.snapshot(time.Now())
			require.NotNil(t, snapshot.headerMs)
			require.GreaterOrEqual(t, *snapshot.headerMs, 200+int(headerDelay.Milliseconds()))
			require.Nil(t, snapshot.firstOutputMs, "HTTP headers cannot manufacture model output")
			body, err := io.ReadAll(resp.Body)
			require.NoError(t, err)
			require.Contains(t, string(body), "hello")
		})
	}
}

func TestGatewayPerformanceTrustedUpstreamMetricsAndFailure(t *testing.T) {
	p := NewGatewayPerformance(time.Now().Add(-time.Second), true)
	ctx := WithGatewayPerformance(context.Background(), p)
	p.observeHeaders(p.beginAttempt(), &http.Response{StatusCode: 200}, nil, time.Now())
	p.ObserveFlush(time.Now())
	observeBedrockInternalTTFT(ctx, []byte(`{"amazon-bedrock-invocationMetrics":{"firstByteLatency":123}}`))
	raw := 500
	usage := &UsageLog{Stream: true, FirstTokenMs: &raw}
	applyGatewayPerformanceToUsageLog(ctx, usage, nil, nil)
	require.Equal(t, 123, *usage.UpstreamInternalTTFTMs)
	require.Equal(t, "bedrock_invocation_metrics.firstByteLatency", *usage.UpstreamTTFTSource)
	account := &Account{Extra: map[string]any{"upstream_ttft_header": "X-Provider-TTFT", "upstream_ttft_unit": "s"}}
	headers := http.Header{"X-Provider-Ttft": []string{"0.125"}}
	applyGatewayPerformanceToUsageLog(ctx, usage, account, headers)
	require.Equal(t, 125, *usage.UpstreamInternalTTFTMs)
	require.Equal(t, "header:X-Provider-Ttft;unit=s", *usage.UpstreamTTFTSource)
	for _, value := range []string{"-1", "NaN", "Inf", "99999999999999999", "nonsense"} {
		headers.Set("X-Provider-TTFT", value)
		ms, source := configuredUpstreamInternalTTFT(account, headers)
		require.Nil(t, ms)
		require.Nil(t, source)
	}
	headers.Set("X-Provider-TTFT", "0")
	ms, _ := configuredUpstreamInternalTTFT(account, headers)
	require.NotNil(t, ms)
	require.Zero(t, *ms)
	ms, _ = configuredUpstreamInternalTTFT(&Account{}, headers)
	require.Nil(t, ms, "unsolicited header cannot become trusted internal TTFT")
	p.MarkFailed()
	applyGatewayPerformanceToUsageLog(ctx, usage, nil, nil)
	require.Equal(t, raw, *usage.DisplayFirstTokenMs)
	require.Equal(t, "original_fallback", *usage.TTFTDisplaySource)
}
