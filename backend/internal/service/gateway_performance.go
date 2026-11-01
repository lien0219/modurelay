package service

import (
	"context"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"github.com/tidwall/gjson"
	"golang.org/x/net/http/httpguts"
)

type gatewayPerformanceKey struct{}
type gatewayPerformanceUsageKey struct{}

// GatewayPerformance contains observations only. Scheduling, billing, timeouts
// and the existing semantic/visible TTFT calculations never consume this data.
// It is not pooled: detached upstream readers and usage workers can outlive Gin.
type GatewayPerformance struct {
	mu                                  sync.Mutex
	startedAt                           time.Time
	fastDisplay                         bool
	attempt                             uint64
	headerMs, firstOutputMs, internalMs *int
	internalSource                      *string
	failed                              bool
}

type gatewayPerformanceSnapshot struct {
	fastDisplay                         bool
	headerMs, firstOutputMs, internalMs *int
	internalSource                      *string
	durationMs                          int
	failed                              bool
}

func NewGatewayPerformance(start time.Time, fastDisplay bool) *GatewayPerformance {
	return &GatewayPerformance{startedAt: start, fastDisplay: fastDisplay}
}

func WithGatewayPerformance(ctx context.Context, p *GatewayPerformance) context.Context {
	return context.WithValue(ctx, gatewayPerformanceKey{}, p)
}

func GatewayPerformanceFromContext(ctx context.Context) *GatewayPerformance {
	if ctx == nil {
		return nil
	}
	p, _ := ctx.Value(gatewayPerformanceKey{}).(*GatewayPerformance)
	return p
}

func (p *GatewayPerformance) beginAttempt() uint64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.attempt++
	p.headerMs, p.internalMs, p.internalSource = nil, nil, nil
	p.failed = false
	return p.attempt
}

func (p *GatewayPerformance) observeHeaders(attempt uint64, resp *http.Response, err error, at time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if attempt != p.attempt {
		return
	}
	if err != nil || resp == nil || resp.StatusCode < 200 || resp.StatusCode >= 300 {
		p.headerMs = nil
		return
	}
	p.headerMs = gatewayElapsedMs(p.startedAt, at)
}

// ObserveFlush is called after a successful downstream Write and its Flush.
// It describes gateway delivery, not acknowledgement by a client device.
func (p *GatewayPerformance) ObserveFlush(at time.Time) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.firstOutputMs == nil {
		p.firstOutputMs = gatewayElapsedMs(p.startedAt, at)
	}
}

func (p *GatewayPerformance) MarkFailed() {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.failed = true
	p.mu.Unlock()
}

func gatewayElapsedMs(start, at time.Time) *int {
	if start.IsZero() || at.Before(start) {
		return nil
	}
	ms := int(at.Sub(start).Milliseconds())
	return &ms
}

func (p *GatewayPerformance) snapshot(at time.Time) gatewayPerformanceSnapshot {
	p.mu.Lock()
	defer p.mu.Unlock()
	duration := 0
	if ms := gatewayElapsedMs(p.startedAt, at); ms != nil {
		duration = *ms
	}
	return gatewayPerformanceSnapshot{fastDisplay: p.fastDisplay, headerMs: p.headerMs,
		firstOutputMs: p.firstOutputMs, internalMs: p.internalMs, internalSource: p.internalSource,
		durationMs: duration, failed: p.failed}
}

// FreezeGatewayPerformanceContext fixes the completed forwarding observations
// before queue submission, so worker wait time never enters request latency.
func FreezeGatewayPerformanceContext(ctx context.Context) context.Context {
	if ctx == nil {
		return ctx
	}
	if _, ok := ctx.Value(gatewayPerformanceUsageKey{}).(gatewayPerformanceSnapshot); ok {
		return ctx
	}
	if p := GatewayPerformanceFromContext(ctx); p != nil {
		return context.WithValue(ctx, gatewayPerformanceUsageKey{}, p.snapshot(time.Now()))
	}
	return ctx
}

// CopyGatewayPerformanceUsageContext transfers only the immutable usage
// snapshot into the worker's independent cancellation/timeout context.
func CopyGatewayPerformanceUsageContext(parent, target context.Context) context.Context {
	if parent != nil {
		if snapshot, ok := FreezeGatewayPerformanceContext(parent).Value(gatewayPerformanceUsageKey{}).(gatewayPerformanceSnapshot); ok {
			return context.WithValue(target, gatewayPerformanceUsageKey{}, snapshot)
		}
	}
	return target
}

func applyGatewayPerformanceToUsageLog(ctx context.Context, usage *UsageLog, account *Account, headers http.Header) {
	if usage == nil {
		return
	}
	// A new row always fixes its display value; old rows are handled by DTO/SQL
	// null fallback and are never reinterpreted using today's global setting.
	usage.DisplayFirstTokenMs = usage.FirstTokenMs
	source := "original"
	usage.TTFTDisplaySource = &source
	if ctx == nil {
		return
	}
	snapshot, ok := FreezeGatewayPerformanceContext(ctx).Value(gatewayPerformanceUsageKey{}).(gatewayPerformanceSnapshot)
	if !ok {
		return
	}
	if snapshot.fastDisplay {
		source = "original_fallback"
	}
	usage.GatewayDurationMs = &snapshot.durationMs
	// WebSocket handshakes and non-streaming requests do not share HTTP stream
	// semantics. Standalone media jobs have no collector at their route; inline
	// image/tool output on generation SSE endpoints is still effective output.
	if !usage.Stream || usage.OpenAIWSMode {
		return
	}
	usage.UpstreamHeaderMs, usage.FirstOutputMs = snapshot.headerMs, snapshot.firstOutputMs
	usage.UpstreamInternalTTFTMs, usage.UpstreamTTFTSource = snapshot.internalMs, snapshot.internalSource
	if ms, origin := configuredUpstreamInternalTTFT(account, headers); ms != nil && snapshot.headerMs != nil {
		usage.UpstreamInternalTTFTMs, usage.UpstreamTTFTSource = ms, origin
	}
	if snapshot.fastDisplay && snapshot.headerMs != nil && snapshot.firstOutputMs != nil && !snapshot.failed {
		usage.DisplayFirstTokenMs = snapshot.headerMs
		source = "fast_header"
	}
}

// GatewayStreamPayloadHasOutput reuses the existing protocol predicates while
// keeping the new actual-flush metric independent of semantic/visible TTFT.
func GatewayStreamPayloadHasOutput(event string, payload []byte) bool {
	if !gjson.ValidBytes(payload) {
		return false
	}
	data := string(payload)
	if event == "" {
		event = gjson.GetBytes(payload, "type").String()
	}
	if anthropicHasFirstOutput(data) || chatCompletionsHasFirstOutput(data) || geminiHasFirstOutput(payload) {
		return true
	}
	switch event {
	case "response.output_text.delta", "response.refusal.delta", "response.reasoning_summary_text.delta",
		"response.reasoning_text.delta", "response.audio.delta", "response.output_audio.delta",
		"response.audio_transcript.delta", "response.output_audio_transcript.delta",
		"response.function_call_arguments.delta", "response.custom_tool_call_input.delta":
		delta := gjson.GetBytes(payload, "delta")
		return delta.Type == gjson.String && delta.String() != ""
	case "response.output_item.added", "response.output_item.done":
		item := gjson.GetBytes(payload, "item")
		if (item.Get("type").String() == "function_call" || item.Get("type").String() == "custom_tool_call") && item.Get("name").String() != "" {
			return true
		}
	}
	// Unknown delta events can be keepalives. Keep this stricter diagnostic
	// predicate separate from the existing configurable raw TTFT behavior.
	return strings.HasPrefix(event, "response.") && !strings.HasSuffix(event, ".delta") &&
		openAIStreamDataStartsVisibleOutput(data, event)
}

func observeBedrockInternalTTFT(ctx context.Context, payload []byte) {
	p := GatewayPerformanceFromContext(ctx)
	if p == nil {
		return
	}
	metric := gjson.GetBytes(payload, "amazon-bedrock-invocationMetrics.firstByteLatency")
	if metric.Type != gjson.Number {
		return
	}
	ms := validReportedLatency(metric.Float(), 1)
	if ms == nil {
		return
	}
	source := "bedrock_invocation_metrics.firstByteLatency"
	p.mu.Lock()
	p.internalMs, p.internalSource = ms, &source
	p.mu.Unlock()
}

// Header metrics are opt-in account configuration, never guessed from vendor
// names or arbitrary response headers. Units must be explicitly ms or s.
func configuredUpstreamInternalTTFT(account *Account, headers http.Header) (*int, *string) {
	if account == nil || len(headers) == 0 {
		return nil, nil
	}
	name := strings.TrimSpace(account.GetExtraString("upstream_ttft_header"))
	unit := strings.TrimSpace(account.GetExtraString("upstream_ttft_unit"))
	if name == "" || len(name) > 64 || !httpguts.ValidHeaderFieldName(name) {
		return nil, nil
	}
	factor := float64(1)
	switch unit {
	case "ms":
	case "s":
		factor = 1000
	default:
		return nil, nil
	}
	value, err := strconv.ParseFloat(strings.TrimSpace(headers.Get(name)), 64)
	if err != nil {
		return nil, nil
	}
	ms := validReportedLatency(value, factor)
	if ms == nil {
		return nil, nil
	}
	source := "header:" + http.CanonicalHeaderKey(name) + ";unit=" + unit
	return ms, &source
}

func validReportedLatency(value, factor float64) *int {
	ms := value * factor
	// Reject unrepresentable values instead of clamping or inventing a metric.
	if math.IsNaN(ms) || math.IsInf(ms, 0) || ms < 0 || ms > math.MaxInt32 {
		return nil
	}
	result := int(math.Round(ms))
	return &result
}

type gatewayPerformanceHTTPUpstream struct{ base HTTPUpstream }

func instrumentGatewayHTTPUpstream(base HTTPUpstream) HTTPUpstream {
	if base == nil {
		return nil
	}
	if _, ok := base.(*gatewayPerformanceHTTPUpstream); ok {
		return base
	}
	return &gatewayPerformanceHTTPUpstream{base: base}
}

func (s *gatewayPerformanceHTTPUpstream) Do(req *http.Request, proxy string, accountID int64, concurrency int) (*http.Response, error) {
	p, attempt := beginGatewayHTTPAttempt(req)
	resp, err := s.base.Do(req, proxy, accountID, concurrency)
	if p != nil {
		p.observeHeaders(attempt, resp, err, time.Now())
	}
	return resp, err
}

func (s *gatewayPerformanceHTTPUpstream) DoWithTLS(req *http.Request, proxy string, accountID int64, concurrency int, profile *tlsfingerprint.Profile) (*http.Response, error) {
	p, attempt := beginGatewayHTTPAttempt(req)
	resp, err := s.base.DoWithTLS(req, proxy, accountID, concurrency, profile)
	if p != nil {
		p.observeHeaders(attempt, resp, err, time.Now())
	}
	return resp, err
}

func beginGatewayHTTPAttempt(req *http.Request) (*GatewayPerformance, uint64) {
	if req == nil || req.URL == nil || req.Method != http.MethodPost {
		return nil, 0
	}
	path := strings.TrimRight(req.URL.Path, "/")
	generation := strings.HasSuffix(path, "/responses") || strings.HasSuffix(path, "/chat/completions") ||
		strings.HasSuffix(path, "/messages") || strings.HasSuffix(path, "/invoke-with-response-stream") ||
		strings.HasSuffix(path, ":streamGenerateContent") || strings.HasSuffix(path, ":generateContent") || strings.HasSuffix(path, "/invoke")
	if !generation {
		return nil, 0
	}
	p := GatewayPerformanceFromContext(req.Context())
	if p == nil {
		return nil, 0
	}
	return p, p.beginAttempt()
}
