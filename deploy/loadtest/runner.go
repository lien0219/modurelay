package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"math"
	"net"
	"net/http"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Observation struct {
	Sequence               uint64
	Status                 int
	Protocol               string
	Code                   string
	Bytes                  int64
	Headers                time.Duration
	FirstBody              time.Duration
	SemanticTTFT           time.Duration
	SemanticAt, TerminalAt time.Time
	Latency                time.Duration
	HasHeaders             bool
	HasBody                bool
	HasSemantic            bool
	GatewayRequestID       string
	BillingCorrelationID   string
}

type RequestAudit struct {
	RunID                string     `json:"run_id"`
	Shard                int        `json:"shard"`
	Sequence             uint64     `json:"sequence"`
	ClientRequestID      string     `json:"client_request_id"`
	GatewayRequestID     string     `json:"gateway_request_id,omitempty"`
	BillingCorrelationID string     `json:"billing_correlation_id,omitempty"`
	CompletedAt          time.Time  `json:"completed_at"`
	SemanticAt           *time.Time `json:"semantic_at,omitempty"`
	SemanticTTFTUS       *int64     `json:"semantic_ttft_us,omitempty"`
	HTTPStatus           int        `json:"http_status"`
	Success              bool       `json:"success"`
	ErrorClass           string     `json:"error_class,omitempty"`
}

func safeID(s string) string {
	if len(s) == 0 || len(s) > 160 {
		return ""
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("._:-", c)) {
			return ""
		}
	}
	return s
}

// The gateway generates a UUID for X-Client-Request-ID. Do not put arbitrary
// echoed strings, auth keys, or provider data into the per-request evidence.
func safeBillingCorrelationID(id, key string) string {
	if len(id) != 36 || strings.Contains(id, key) {
		return ""
	}
	for i := range len(id) {
		b := id[i]
		switch i {
		case 8, 13, 18, 23:
			if b != '-' {
				return ""
			}
		default:
			if !(b >= '0' && b <= '9' || b >= 'a' && b <= 'f') {
				return ""
			}
		}
	}
	return id
}

func clientRequestID(runID string, shard int, seq uint64) string {
	return "loadtest-" + runID + "-" + strconv.Itoa(shard) + "-" + strconv.FormatUint(seq, 10)
}

func request(ctx context.Context, client *http.Client, c Config, payload []byte, key, runID string, seq uint64) Observation {
	o := Observation{Sequence: seq}
	start := time.Now()
	requestCtx, cancel := context.WithTimeout(ctx, c.Timeout)
	defer cancel()
	req, _ := http.NewRequestWithContext(requestCtx, http.MethodPost, c.BaseURL+c.Endpoint, bytes.NewReader(payload))
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Request-ID", clientRequestID(runID, c.ShardIndex, seq))
	req.Header.Set("X-Loadtest-Run-ID", runID)
	if c.Stream {
		req.Header.Set("Accept", "text/event-stream")
	}
	resp, err := client.Do(req)
	if err != nil {
		o.Code = "transport_error"
		if requestCtx.Err() == context.DeadlineExceeded {
			o.Code = "timeout"
		} else if ctx.Err() != nil {
			o.Code = "cancelled"
		}
		o.Latency = time.Since(start)
		return o
	}
	defer resp.Body.Close()
	o.Headers, o.HasHeaders = time.Since(start), true
	o.Status, o.Protocol = resp.StatusCode, resp.Proto
	if c.AuditEnabled {
		o.GatewayRequestID = safeID(resp.Header.Get("X-Request-ID"))
		if strings.Contains(o.GatewayRequestID, key) {
			o.GatewayRequestID = ""
		}
		o.BillingCorrelationID = safeBillingCorrelationID(resp.Header.Get("X-Client-Request-ID"), key)
	}
	reader := &bodyReader{r: resp.Body, max: c.MaxResponseBytes}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		o.Code = "http_error"
		// A rejected request must not allocate an arbitrarily large error body.
		_, _ = io.Copy(io.Discard, io.LimitReader(reader, 65536))
	} else if c.Stream {
		if !strings.HasPrefix(strings.ToLower(resp.Header.Get("Content-Type")), "text/event-stream") {
			o.Code = "unexpected_content_type"
			_, _ = io.Copy(io.Discard, io.LimitReader(reader, 65536))
		} else {
			o.Code = readSSEWithTerminal(reader, c.MaxEventBytes, func() {
				o.SemanticAt = time.Now()
				o.SemanticTTFT, o.HasSemantic = o.SemanticAt.Sub(start), true
			}, func() { o.TerminalAt = time.Now() })
		}
	} else {
		body, readErr := io.ReadAll(reader)
		if readErr != nil {
			o.Code = "body_read_error"
		} else {
			o.Code = nonstreamOutput(body)
			if o.Code == "" {
				o.SemanticTTFT, o.HasSemantic = time.Since(start), true
			}
		}
	}
	o.Bytes = reader.bytes
	if !reader.first.IsZero() {
		o.FirstBody, o.HasBody = reader.first.Sub(start), true
	}
	if reader.tooBig {
		o.Code = "response_too_large"
	}
	if requestCtx.Err() == context.DeadlineExceeded {
		o.Code = "timeout"
	} else if ctx.Err() != nil && o.Code != "" {
		o.Code = "cancelled"
	}
	o.Latency = time.Since(start)
	return o
}

func waitUntil(ctx context.Context, when time.Time) bool {
	delay := time.Until(when)
	if delay <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return ctx.Err() == nil
	case <-ctx.Done():
		return false
	}
}

type startLimiter struct {
	mu   sync.Mutex
	next time.Time
	step time.Duration
}

func (l *startLimiter) wait(ctx context.Context) bool {
	if l.step == 0 {
		return ctx.Err() == nil
	}
	l.mu.Lock()
	if l.next.Before(time.Now()) {
		l.next = time.Now()
	}
	at := l.next
	l.next = l.next.Add(l.step)
	l.mu.Unlock()
	return waitUntil(ctx, at)
}

func runLoad(parent context.Context, c Config, payload []byte, apiKeys []string, metricsKey, runID, evidence string, audit *os.File) Report {
	c.APIKeyPoolSize = len(apiKeys)
	c.AuditEnabled = audit != nil
	report := newReport(c, runID, evidence)
	drainCtx, stopWatching := watchDrainFile(parent, c.DrainFile)
	defer stopWatching()
	for _, target := range c.MetricsTargets {
		if drainCtx.Err() != nil {
			break
		}
		report.Metrics = append(report.Metrics, MetricPair{Target: target, Before: scrape(drainCtx, target, metricsKey)})
	}
	start := c.StartAt
	if start.IsZero() {
		start = time.Now()
	}
	if !waitUntil(drainCtx, start) {
		report.StartedAt, report.FinishedAt, report.Interrupted = time.Now(), time.Now(), true
		report.StopReason = drainStopReason(drainCtx)
		report.finalize()
		return report
	}
	report.StartedAt = time.Now()
	overlap := sseOverlapAccumulator{first: ceilUnixSecond(report.StartedAt)}
	ctx, cancel := context.WithCancel(parent)
	if c.Duration > 0 {
		cancel()
		ctx, cancel = context.WithDeadline(parent, report.StartedAt.Add(c.Duration))
	}
	defer cancel()
	startCtx := ctx
	if c.DrainFile != "" {
		var stopStarts context.CancelFunc
		startCtx, stopStarts = context.WithCancel(ctx)
		unlink := context.AfterFunc(drainCtx, stopStarts)
		defer unlink()
		defer stopStarts()
	}
	transport := &http.Transport{Proxy: http.ProxyFromEnvironment,
		DialContext:     (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		MaxConnsPerHost: c.LocalConcurrency, MaxIdleConns: c.LocalConcurrency,
		MaxIdleConnsPerHost: c.LocalConcurrency, IdleConnTimeout: 90 * time.Second,
		TLSHandshakeTimeout: 10 * time.Second, ForceAttemptHTTP2: true, DisableCompression: true}
	client := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	var mu sync.Mutex
	var sequence atomic.Uint64
	var inFlight atomic.Int64
	limiter := startLimiter{}
	if c.Rate > 0 {
		limiter.step = time.Duration(math.Max(1, float64(time.Second)*float64(c.Shards)/c.Rate))
	}
	var encoder *json.Encoder
	var auditBuffer *bufio.Writer
	if audit != nil {
		// One bounded buffer per shard. Avoid a write syscall for every row
		// while holding the collector mutex. The report checks the final flush.
		auditBuffer = bufio.NewWriterSize(audit, 64<<10)
		encoder = json.NewEncoder(auditBuffer)
	}
	observe := func(o Observation) {
		mu.Lock()
		defer mu.Unlock()
		report.Summary.Attempted++
		report.Summary.Bytes += o.Bytes
		if o.Status > 0 {
			report.Summary.HTTPStatuses[strconv.Itoa(o.Status)]++
		}
		if o.Protocol != "" {
			report.Summary.HTTPProtocols[o.Protocol]++
		}
		if o.Code == "" {
			if c.Stream && !o.SemanticAt.IsZero() && !o.TerminalAt.IsZero() {
				// Project monotonic local observations onto the run's UTC origin.
				base := report.StartedAt.UTC()
				overlap.add(base.Add(o.SemanticAt.Sub(report.StartedAt)), base.Add(o.TerminalAt.Sub(report.StartedAt)))
			}
			report.Summary.Succeeded++
		} else {
			report.Summary.Failed++
			report.Summary.Errors[o.Code]++
		}
		measure := func(name string, duration time.Duration) {
			h := report.Histograms[name]
			h.observe(duration)
			report.Histograms[name] = h
		}
		measure("latency", o.Latency)
		if o.Code == "" {
			measure("successful_latency", o.Latency)
		}
		if o.HasHeaders {
			measure("response_headers", o.Headers)
		}
		if o.HasBody {
			measure("first_body_byte", o.FirstBody)
		}
		if o.HasSemantic {
			measure("semantic_ttft", o.SemanticTTFT)
		}
		if encoder != nil {
			row := RequestAudit{RunID: runID, Shard: c.ShardIndex, Sequence: o.Sequence,
				ClientRequestID: clientRequestID(runID, c.ShardIndex, o.Sequence), GatewayRequestID: o.GatewayRequestID,
				BillingCorrelationID: o.BillingCorrelationID,
				CompletedAt:          time.Now().UTC(), HTTPStatus: o.Status, Success: o.Code == "", ErrorClass: o.Code}
			if c.Stream && o.HasSemantic && !o.SemanticAt.IsZero() {
				at, elapsed := o.SemanticAt.UTC(), o.SemanticTTFT.Microseconds()
				row.SemanticAt, row.SemanticTTFTUS = &at, &elapsed
			}
			if encoder.Encode(row) != nil {
				report.Summary.Errors["audit_write_error"]++
				encoder = nil
				cancel()
			}
		}
	}
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	report.Generator.HeapBeforeBytes, report.Generator.HeapPeakBytes = mem.HeapAlloc, mem.HeapAlloc
	report.Generator.GoroutinesBefore, report.Generator.GoroutinesPeak = runtime.NumGoroutine(), runtime.NumGoroutine()
	sampleDone, samplerStopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(samplerStopped)
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-sampleDone:
				return
			case <-ticker.C:
				runtime.ReadMemStats(&mem)
				report.Generator.HeapPeakBytes = max(report.Generator.HeapPeakBytes, mem.HeapAlloc)
				report.Generator.GoroutinesPeak = max(report.Generator.GoroutinesPeak, runtime.NumGoroutine())
			}
		}
	}()
	var workers sync.WaitGroup
	for i := 0; i < c.LocalConcurrency; i++ {
		workers.Add(1)
		go func(index int) {
			defer workers.Done()
			apiKey := apiKeyForWorker(apiKeys, c.Shards, c.ShardIndex, index)
			if !waitUntil(startCtx, report.StartedAt.Add(time.Duration(int64(c.Ramp)*int64(index)/int64(c.LocalConcurrency)))) {
				return
			}
			for startCtx.Err() == nil {
				seq := sequence.Add(1)
				if c.Requests > 0 && seq > c.LocalRequests {
					return
				}
				if !limiter.wait(startCtx) || drainCtx.Err() != nil {
					return
				}
				active := inFlight.Add(1)
				mu.Lock()
				report.Summary.PeakInFlight = max(report.Summary.PeakInFlight, active)
				mu.Unlock()
				o := request(ctx, client, c, payload, apiKey, runID, seq)
				inFlight.Add(-1)
				observe(o)
			}
		}(i)
	}
	workers.Wait()
	report.FinishedAt = time.Now()
	stopWatching()
	report.StopReason = drainStopReason(drainCtx)
	if encoder != nil && auditBuffer.Flush() != nil {
		report.Summary.Errors["audit_write_error"]++
	}
	if c.Stream {
		end := report.StartedAt.UTC().Add(report.FinishedAt.Sub(report.StartedAt))
		if report.FinishedAt.Before(end) {
			end = report.FinishedAt
		}
		report.SSEOverlap = overlap.finish(end)
	}
	report.Interrupted = report.StopReason != "" || parent.Err() != nil || report.Summary.Errors["audit_write_error"] != 0
	close(sampleDone)
	<-samplerStopped
	transport.CloseIdleConnections()
	runtime.ReadMemStats(&mem)
	report.Generator.HeapAfterBytes = mem.HeapAlloc
	report.Generator.HeapPeakBytes = max(report.Generator.HeapPeakBytes, mem.HeapAlloc)
	report.Generator.GoroutinesAfter = runtime.NumGoroutine()
	report.Generator.GoroutinesPeak = max(report.Generator.GoroutinesPeak, report.Generator.GoroutinesAfter)
	for i := range report.Metrics {
		report.Metrics[i].After = scrape(parent, report.Metrics[i].Target, metricsKey)
	}
	report.finalize()
	return report
}
