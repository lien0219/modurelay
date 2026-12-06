package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestGatewayPerformanceResponseWaitFallbacks(t *testing.T) {
	start := time.Now().Add(-time.Second)
	for _, name := range []string{
		"missing-trace", "missing-write", "missing-byte", "early-response",
		"write-error", "multiple-writes", "transport-retry",
		"unsuccessful-status", "transport-error", "failed-stream", "no-output", "nonstreaming", "websocket",
	} {
		t.Run(name, func(t *testing.T) {
			p := NewGatewayPerformance(start, true)
			attempt := p.beginAttempt()
			w := p.responseWait
			if name != "missing-trace" && name != "missing-write" {
				info := httptrace.WroteRequestInfo{}
				if name == "write-error" {
					info.Err = io.ErrUnexpectedEOF
				}
				w.wroteRequest(info, start.Add(100*time.Millisecond))
			}
			if name != "missing-trace" && name != "missing-byte" {
				at := start.Add(350 * time.Millisecond)
				if name == "early-response" {
					at = start.Add(50 * time.Millisecond)
				}
				w.firstResponseByte(at)
			}
			req, err := http.NewRequestWithContext(WithGatewayPerformance(context.Background(), p), http.MethodPost, "https://example.test/v1/responses", nil)
			require.NoError(t, err)
			trace := httptrace.ContextClientTrace(p.traceResponseWait(req, attempt).Context())
			switch name {
			case "multiple-writes":
				w.wroteRequest(httptrace.WroteRequestInfo{}, start.Add(200*time.Millisecond))
			case "transport-retry":
				trace.GotConn(httptrace.GotConnInfo{})
				trace.GotConn(httptrace.GotConnInfo{})
			}
			resp := &http.Response{StatusCode: http.StatusOK}
			var upstreamErr error
			if name == "unsuccessful-status" {
				resp.StatusCode = http.StatusTooManyRequests
			}
			if name == "transport-error" {
				upstreamErr = context.DeadlineExceeded
			}
			p.observeHeaders(attempt, resp, upstreamErr, start.Add(500*time.Millisecond))
			if name != "no-output" {
				p.ObserveFlush(start.Add(600 * time.Millisecond))
			}
			if name == "failed-stream" {
				p.MarkFailed()
			}
			raw := 1000
			usage := &UsageLog{Stream: name != "nonstreaming", OpenAIWSMode: name == "websocket", FirstTokenMs: &raw}
			applyGatewayPerformanceToUsageLog(req.Context(), usage, nil, nil)
			require.Equal(t, raw, *usage.DisplayFirstTokenMs)
			require.Equal(t, raw, *usage.FirstTokenMs)
			require.Equal(t, "original_fallback", *usage.TTFTDisplaySource)
		})
	}
}

func TestGatewayPerformanceResponseWaitAttemptIsolationAndZero(t *testing.T) {
	start := time.Now().Add(-time.Second)
	p := NewGatewayPerformance(start, true)
	first := p.beginAttempt()
	old := p.responseWait
	second := p.beginAttempt()
	current := p.responseWait
	req := httptest.NewRequest(http.MethodPost, "https://example.test/v1/responses", nil)
	require.Same(t, req, p.traceResponseWait(req, first), "a stale attempt must not attach to the newer collector")
	current.wroteRequest(httptrace.WroteRequestInfo{}, start.Add(200*time.Millisecond))
	current.firstResponseByte(start.Add(200 * time.Millisecond))
	p.observeHeaders(second, &http.Response{StatusCode: 200}, nil, start.Add(500*time.Millisecond))
	// Late events for an earlier attempt must not poison the final attempt.
	old.wroteRequest(httptrace.WroteRequestInfo{Err: io.ErrUnexpectedEOF}, start)
	old.firstResponseByte(start.Add(900 * time.Millisecond))
	p.observeHeaders(first, nil, context.DeadlineExceeded, start.Add(950*time.Millisecond))
	p.ObserveFlush(start.Add(600 * time.Millisecond))
	ctx := FreezeGatewayPerformanceContext(WithGatewayPerformance(context.Background(), p))
	// Queued snapshots also remain unchanged by subsequent trace callbacks.
	current.wroteRequest(httptrace.WroteRequestInfo{Err: io.ErrUnexpectedEOF}, time.Now())
	raw := 700
	usage := &UsageLog{Stream: true, FirstTokenMs: &raw}
	applyGatewayPerformanceToUsageLog(ctx, usage, nil, nil)
	require.NotNil(t, usage.DisplayFirstTokenMs)
	require.Zero(t, *usage.DisplayFirstTokenMs)
	require.Equal(t, 500, *usage.UpstreamHeaderMs)
	require.Equal(t, "fast_first_byte", *usage.TTFTDisplaySource)
}

func TestGatewayPerformanceFastDisplayUsesResponseWait(t *testing.T) {
	for _, h2 := range []bool{false, true} {
		for _, fast := range []bool{false, true} {
			t.Run(map[bool]string{false: "http1", true: "http2"}[h2]+map[bool]string{false: "/off", true: "/on"}[fast], func(t *testing.T) {
				written := make(chan struct{})
				server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					_, _ = io.Copy(io.Discard, r.Body)
					select {
					case <-written:
					case <-r.Context().Done():
						return
					}
					w.Header().Set("Content-Type", "text/event-stream")
					_, _ = io.WriteString(w, "data: hello\n\n")
				}))
				server.EnableHTTP2 = h2
				server.StartTLS()
				defer server.Close()
				p := NewGatewayPerformance(time.Now().Add(-2*time.Second), fast)
				ctx, cancel := context.WithTimeout(WithGatewayPerformance(context.Background(), p), 5*time.Second)
				defer cancel()
				// Existing hooks must continue to run when instrumentation is installed.
				ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{WroteRequest: func(httptrace.WroteRequestInfo) { close(written) }})
				req, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL+"/v1/responses", strings.NewReader(`{"stream":true}`))
				require.NoError(t, err)
				upstream := instrumentGatewayHTTPUpstream(gatewayPerformanceTestUpstream{fn: server.Client().Do})
				resp, err := upstream.Do(req, "", 1, 1)
				require.NoError(t, err)
				defer func() { _ = resp.Body.Close() }()
				require.Equal(t, map[bool]int{false: 1, true: 2}[h2], resp.ProtoMajor)
				body, err := io.ReadAll(resp.Body)
				require.NoError(t, err)
				require.Equal(t, "data: hello\n\n", string(body))
				p.ObserveFlush(time.Now())
				raw := 5000
				usage := &UsageLog{Stream: true, FirstTokenMs: &raw}
				applyGatewayPerformanceToUsageLog(ctx, usage, nil, nil)
				require.Equal(t, raw, *usage.FirstTokenMs)
				require.GreaterOrEqual(t, *usage.UpstreamHeaderMs, 2000)
				if fast {
					require.Less(t, *usage.DisplayFirstTokenMs, *usage.UpstreamHeaderMs-1800, "display excludes work before the request was written")
					require.Equal(t, "fast_first_byte", *usage.TTFTDisplaySource)
				} else {
					require.Equal(t, raw, *usage.DisplayFirstTokenMs)
					require.Equal(t, "original", *usage.TTFTDisplaySource)
				}
			})
		}
	}
}

func TestGatewayPerformanceTracePreservesResponseHeaderLimit(t *testing.T) {
	for _, h2 := range []bool{false, true} {
		for _, fast := range []bool{false, true} {
			t.Run(map[bool]string{false: "http1", true: "http2"}[h2]+map[bool]string{false: "/off", true: "/on"}[fast], func(t *testing.T) {
				protocol := make(chan int, 1)
				server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					protocol <- r.ProtoMajor
					w.Header().Set("X-Padding", strings.Repeat("a", 300))
					for i := 0; i < 12; i++ {
						w.WriteHeader(http.StatusEarlyHints)
					}
					w.WriteHeader(http.StatusOK)
					_, _ = io.WriteString(w, "data: hello\n\n")
				}))
				server.EnableHTTP2 = h2
				server.StartTLS()
				defer server.Close()
				client := server.Client()
				baseTransport, ok := client.Transport.(*http.Transport)
				require.True(t, ok, "test server client must use an HTTP transport")
				transport := baseTransport.Clone()
				transport.MaxResponseHeaderBytes = 1024
				defer transport.CloseIdleConnections()
				client.Transport = transport
				p := NewGatewayPerformance(time.Now(), fast)
				ctx, cancel := context.WithTimeout(WithGatewayPerformance(context.Background(), p), 5*time.Second)
				defer cancel()
				req, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL+"/v1/responses", nil)
				require.NoError(t, err)
				upstream := instrumentGatewayHTTPUpstream(gatewayPerformanceTestUpstream{fn: client.Do})
				resp, err := upstream.Do(req, "", 1, 1)
				if resp != nil {
					_ = resp.Body.Close()
				}
				require.Error(t, err, "fast display must retain the cumulative informational-header limit")
				require.NotErrorIs(t, err, context.DeadlineExceeded, "the existing header budget must reject the response before timeout")
				require.Equal(t, map[bool]int{false: 1, true: 2}[h2], <-protocol)
			})
		}
	}
}
