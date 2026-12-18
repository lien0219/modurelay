package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestShardingAndResourceGuards(t *testing.T) {
	for _, target := range []int{10000, 50000, 100000, 300000, 500000} {
		total := 0
		shards := (target + 1999) / 2000
		for i := 0; i < shards; i++ {
			c := testConfig("http://127.0.0.1:1")
			c.Concurrency, c.Shards, c.ShardIndex, c.Requests, c.Duration = target, shards, i, 0, time.Minute
			c.MaxLocalConcurrency = 2000
			if err := validate(&c); err != nil {
				t.Fatal(err)
			}
			total += c.LocalConcurrency
			if c.LocalConcurrency > 2000 {
				t.Fatal("budget exceeded")
			}
		}
		if total != target {
			t.Fatalf("target %d got %d", target, total)
		}
	}
	c := testConfig("http://127.0.0.1:1")
	c.Concurrency = 500000
	if validate(&c) == nil {
		t.Fatal("unsharded high target must be rejected")
	}
	for _, raw := range []string{"https://key@example.test", "https://example.test?token=secret", "file:///etc/passwd"} {
		if _, err := checkURL(raw, true); err == nil {
			t.Fatal("unsafe URL accepted")
		}
	}
	for _, base := range []string{"http://localhost:8080", "http://localhost:8080/", "http://localhost:8080/v1", "http://localhost:8080/v1/"} {
		if value, _ := checkURL(base, true); value != "http://localhost:8080" {
			t.Fatalf("base normalized to %s", value)
		}
	}
}

func TestBoundedRateConcurrencyAndDurationCancellation(t *testing.T) {
	server := httptest.NewServer(syntheticHandler("fixture", 10*time.Millisecond, 0))
	defer server.Close()
	c := testConfig(server.URL)
	c.Rate, c.Requests = 50, 12
	c.LocalRequests = 12
	payload, _ := makePayload(c, "", 32)
	r := runLoad(context.Background(), c, payload, []string{"fixture"}, "", "rate", "synthetic_local", nil)
	if r.Summary.Attempted != 12 || r.Summary.Failed != 0 || r.Summary.PeakInFlight > int64(c.LocalConcurrency) || r.ElapsedSeconds < .19 {
		t.Fatalf("bad rate/concurrency accounting: attempted=%d failed=%d peak=%d seconds=%f", r.Summary.Attempted, r.Summary.Failed, r.Summary.PeakInFlight, r.ElapsedSeconds)
	}
	c.Requests, c.LocalRequests, c.Duration, c.Timeout, c.Rate = 0, 0, 30*time.Millisecond, time.Second, 0
	r = runLoad(context.Background(), c, payload, []string{"fixture"}, "", "duration", "synthetic_local", nil)
	if r.ElapsedSeconds > .5 || r.Summary.PeakInFlight > int64(c.LocalConcurrency) {
		t.Fatal("duration/concurrency bound violated")
	}
}

func TestResponseBodyAndAuditAreBoundedAndDoNotLeakSecrets(t *testing.T) {
	secret := "private-fixture-key"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("X-Request-ID", secret)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"error":{"message":"`+secret+strings.Repeat("x", 10000)+`"}}`)
	}))
	defer server.Close()
	c := testConfig(server.URL)
	c.Stream, c.MaxResponseBytes, c.AuditEnabled = false, 4096, true
	audit, err := os.CreateTemp(t.TempDir(), "audit-")
	if err != nil {
		t.Fatal(err)
	}
	r := runLoad(context.Background(), c, []byte(`{}`), []string{secret}, "", "audit", "synthetic_local", audit)
	audit.Close()
	if r.Summary.Errors["response_too_large"] != c.Requests {
		t.Fatalf("missing body limit: %+v", r.Summary.Errors)
	}
	data, _ := json.Marshal(r)
	rows, _ := os.ReadFile(audit.Name())
	if strings.Contains(string(data), secret) || strings.Contains(string(rows), secret) {
		t.Fatal("secret in report/audit")
	}
	if len(strings.Split(strings.TrimSpace(string(rows)), "\n")) != int(c.Requests) {
		t.Fatal("audit coverage missing")
	}
}

func TestMetricsMissingCategoriesAndDiscardSensitiveLabels(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fixture" {
			t.Error("metrics token missing")
		}
		fmt.Fprint(w, "go_goroutines 11\nmodurelay_database_pool_wait_total{pool=\"api private-fixture-key\"} 3\nmodurelay_database_pool_wait_total{pool=\"worker\"} 2\nnot_selected{key=\"private-fixture-key\"} 100\n")
	}))
	defer server.Close()
	s := scrape(context.Background(), server.URL, "fixture")
	if s.Status != "ok" || s.Values["modurelay_database_pool_wait_total"] != 5 {
		t.Fatalf("bad scrape: %+v", s)
	}
	data, _ := json.Marshal(s)
	if strings.Contains(string(data), "private-fixture-key") || len(s.Unavailable) == 0 {
		t.Fatal("labels leaked or missing metrics treated as zero")
	}
	missing := scrape(context.Background(), "http://127.0.0.1:1", "fixture")
	if missing.Status != "unavailable" || len(missing.Unavailable) != len(metricCategories) {
		t.Fatal("unavailable scrape misreported")
	}
}

func fixedReport(run string, d time.Duration, qps float64) Report {
	c := testConfig("http://127.0.0.1:8080")
	c.Requests, c.LocalRequests = 1000, 1000
	r := newReport(c, run, "authenticated_gateway")
	r.Summary.Attempted, r.Summary.Succeeded = 1000, 1000
	r.StartedAt, r.FinishedAt = time.Now(), time.Now().Add(time.Second)
	for name, h := range r.Histograms {
		for i := 0; i < 1000; i++ {
			h.observe(d)
		}
		r.Histograms[name] = h
	}
	r.finalize()
	r.Summary.SuccessfulQPS = qps
	return r
}

func TestComparisonEnforcesOnePercentSameConfigAndUnknownBilling(t *testing.T) {
	b := fixedReport("baseline", 100*time.Millisecond, 1000)
	c := fixedReport("candidate", 100*time.Millisecond, 995)
	r := compareReports(b, c, 100)
	if r.Performance != "pass" || r.BillingIntegrity != "unknown_external_database_audit_required" || r.ProductionReady != "unverified" {
		t.Fatalf("bad passing comparison %+v", r)
	}
	c.Summary.SuccessfulQPS = 980
	if compareReports(b, c, 100).Gates["successful_qps"].Status != "fail" {
		t.Fatal("throughput regression missed")
	}
	c = fixedReport("candidate", 102*time.Millisecond, 1000)
	if compareReports(b, c, 100).Gates["semantic_sse_ttft_p99"].Status != "fail" {
		t.Fatal("TTFT regression missed")
	}
	c = fixedReport("candidate", 100*time.Millisecond, 1000)
	c.Config.Concurrency++
	if compareReports(b, c, 100).Configuration != "different" {
		t.Fatal("different configuration accepted")
	}
	c = fixedReport("candidate", 100*time.Millisecond, 1000)
	if compareReports(b, c, 10000).Performance != "unknown" {
		t.Fatal("undersampled P99 accepted")
	}
	if latencyGate(b.Histograms["latency"], fixedReport("edge", 101*time.Millisecond, 1000).Histograms["latency"], 100).Status != "inconclusive" {
		t.Fatal("boundary uncertainty hidden")
	}
	missing := verifyBillingAudit(filepath.Join(t.TempDir(), "missing"), b, c)
	if !strings.HasPrefix(missing, "unknown") {
		t.Fatal("missing audit accepted")
	}
}

func TestMergeRequiresAllDistinctCompatibleShards(t *testing.T) {
	a, b := fixedReport("cluster", 100*time.Millisecond, 1000), fixedReport("cluster", 100*time.Millisecond, 1000)
	a.Config.Shards, b.Config.Shards, a.Config.ShardIndex, b.Config.ShardIndex = 2, 2, 0, 1
	merged, err := mergeReports([]Report{a, b})
	if err != nil || merged.Summary.Succeeded != 2000 || merged.Histograms["latency"].Count != 2000 || !merged.Summary.PeakIsUpperBound {
		t.Fatalf("merge failed: %v", err)
	}
	if _, err := mergeReports([]Report{a}); err == nil {
		t.Fatal("missing shard accepted")
	}
	if _, err := mergeReports([]Report{a, a}); err == nil {
		t.Fatal("duplicate shard accepted")
	}
	b.StartedAt = a.StartedAt.Add(2 * time.Second)
	if _, err := mergeReports([]Report{a, b}); err == nil {
		t.Fatal("clock skew accepted")
	}
}

func TestOutputNeverOverwritesExistingEvidence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.json")
	if err := writeJSON(path, map[string]string{"status": "first"}); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(path, map[string]string{"status": "second"}); err == nil {
		t.Fatal("existing evidence overwritten")
	}
}

func TestHistogramKeepsPrecisionForLongSSERequests(t *testing.T) {
	h := newHistogram()
	h.observe(45 * time.Minute)
	q := h.quantile(.99)
	if q.LowerMS > float64((45*time.Minute)/time.Millisecond) || q.UpperMS < float64((45*time.Minute)/time.Millisecond) || q.UpperMS/q.LowerMS > 1.00100001 {
		t.Fatalf("long-request histogram lost precision: %+v", q)
	}
}

func TestRunAndMergeCommandsWithRealLocalHTTPAndDistinctShards(t *testing.T) {
	server := httptest.NewServer(syntheticHandler("fixture", 5*time.Millisecond, 0))
	defer server.Close()
	t.Setenv("HARNESS_TEST_API_KEY", "fixture")
	root := t.TempDir()
	start := time.Now().Add(100 * time.Millisecond).UTC().Format(time.RFC3339Nano)
	done := make(chan error, 2)
	for index := 0; index < 2; index++ {
		go func(shard int) {
			done <- runCommand([]string{"--base-url", server.URL, "--model", "synthetic-model", "--api-key-env", "HARNESS_TEST_API_KEY",
				"--stream=false", "--concurrency", "4", "--requests", "32", "--shards", "2", "--shard-index", fmt.Sprint(shard),
				"--run-id", "cli-shared", "--start-at", start, "--out", filepath.Join(root, fmt.Sprintf("shard-%d.json", shard))})
		}(index)
	}
	for i := 0; i < 2; i++ {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	mergedPath := filepath.Join(root, "merged.json")
	if err := mergeCommand([]string{"--in", filepath.Join(root, "shard-0.json"), "--in", filepath.Join(root, "shard-1.json"), "--out", mergedPath}); err != nil {
		t.Fatal(err)
	}
	r, err := readReport(mergedPath)
	if err != nil || r.Summary.Attempted != 32 || r.Summary.Succeeded != 32 || len(r.MergedShards) != 2 {
		t.Fatalf("command pipeline failed: %v", err)
	}
	comparisonPath := filepath.Join(root, "comparison.json")
	if err := compareCommand([]string{"--baseline", mergedPath, "--candidate", mergedPath, "--min-samples", "100", "--out", comparisonPath}); err == nil {
		t.Fatal("undersampled unaudited comparison must exit nonzero")
	}
	data, err := os.ReadFile(comparisonPath)
	if err != nil {
		t.Fatal(err)
	}
	var comparison Comparison
	if json.Unmarshal(data, &comparison) != nil || comparison.BillingIntegrity != "unknown_external_database_audit_required" || comparison.Performance != "unknown" {
		t.Fatal("comparison did not preserve unknown gates")
	}
}

func TestRunLoadRotatesDistinctKeysWithoutWritingSecretsToReports(t *testing.T) {
	var mu sync.Mutex
	seen := make(map[string]struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		key := strings.TrimPrefix(req.Header.Get("Authorization"), "Bearer ")
		mu.Lock()
		seen[key] = struct{}{}
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"message":{"content":"ok"}}]}`)
	}))
	defer server.Close()

	c := testConfig(server.URL)
	c.Stream = false
	c.Concurrency, c.Requests, c.LocalRequests, c.LocalConcurrency = 4, 4, 4, 4
	keys := []string{"credential-a", "credential-b", "credential-c", "credential-d"}
	if err := validateAPIKeyPool(keys, c.Concurrency); err != nil {
		t.Fatal(err)
	}
	payload, err := makePayload(c, "", 32)
	if err != nil {
		t.Fatal(err)
	}
	report := runLoad(context.Background(), c, payload, keys, "", "key-rotation", "synthetic_local", nil)
	if report.Summary.Failed != 0 || len(seen) != len(keys) || report.Config.APIKeyPoolSize != len(keys) {
		t.Fatalf("credentials not distributed as expected: failed=%d seen=%d pool=%d", report.Summary.Failed, len(seen), report.Config.APIKeyPoolSize)
	}
	encoded, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range keys {
		if strings.Contains(string(encoded), key) {
			t.Fatal("API key leaked into report")
		}
	}
}

func TestRequestAuditCapturesSeparateGatewayBillingIdentity(t *testing.T) {
	const gatewayID = "edge-request-12"
	const billingID = "e5c1b856-b9e8-47bb-9463-7ebc5138d0ea"
	const secret = "9b71253f-d5c7-41a0-8f8d-375db35d1514"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("X-Request-ID", gatewayID)
		if req.Header.Get("X-Request-ID") == "loadtest-accounting-0-1" {
			w.Header().Set("X-Client-Request-ID", billingID)
		} else {
			w.Header().Set("X-Client-Request-ID", secret)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"message":{"content":"ok"}}]}`)
	}))
	defer server.Close()
	c := testConfig(server.URL)
	c.Stream, c.AuditEnabled, c.LocalRequests = false, true, 2
	audit, err := os.CreateTemp(t.TempDir(), "audit-")
	if err != nil {
		t.Fatal(err)
	}
	defer audit.Close()
	r := runLoad(context.Background(), c, []byte(`{}`), []string{secret}, "", "accounting", "synthetic_local", audit)
	if r.Summary.Succeeded != 2 || r.Interrupted {
		t.Fatalf("unexpected report %+v", r.Summary)
	}
	data, err := os.ReadFile(audit.Name())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), secret) {
		t.Fatal("credential leaked into audit")
	}
	var checked int
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		var row struct {
			RequestAudit
			BillingID string `json:"billing_correlation_id"`
		}
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			t.Fatal(err)
		}
		if row.GatewayRequestID != gatewayID || row.ClientRequestID != clientRequestID("accounting", 0, row.Sequence) {
			t.Fatal("lost existing request correlation")
		}
		if row.SemanticAt != nil || row.SemanticTTFTUS != nil {
			t.Fatal("non-streaming response recorded as SSE output")
		}
		switch row.Sequence {
		case 1:
			if row.BillingID != billingID {
				t.Fatal("missing gateway-generated billing correlation ID")
			}
		case 2:
			if row.BillingID != "" {
				t.Fatal("reflected auth key must not enter the audit")
			}
		default:
			t.Fatal("unexpected request sequence")
		}
		checked++
	}
	if checked != 2 {
		t.Fatalf("want 2 complete rows, got %d", checked)
	}
}

func TestRequestAuditRecordsSemanticSSETimingOnlyAfterOutput(t *testing.T) {
	const billingID = "e5c1b856-b9e8-47bb-9463-7ebc5138d0ea"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("X-Client-Request-ID", billingID)
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, ": heartbeat\n\ndata: {\"type\":\"response.created\"}\n\n")
		if req.Header.Get("X-Request-ID") == "loadtest-timing-0-1" {
			fmt.Fprint(w, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"fixture output\"}\n\n")
		}
		fmt.Fprint(w, "data: {\"type\":\"response.completed\"}\n\n")
	}))
	defer server.Close()
	c := testConfig(server.URL)
	c.Stream, c.AuditEnabled, c.LocalRequests = true, true, 2
	audit, err := os.CreateTemp(t.TempDir(), "audit-")
	if err != nil {
		t.Fatal(err)
	}
	defer audit.Close()
	start := time.Now()
	r := runLoad(context.Background(), c, []byte(`{}`), []string{"fixture-key"}, "", "timing", "synthetic_local", audit)
	if r.Summary.Succeeded != 1 || r.Summary.Failed != 1 || r.Interrupted {
		t.Fatalf("unexpected report %+v", r.Summary)
	}
	data, err := os.ReadFile(audit.Name())
	if err != nil {
		t.Fatal(err)
	}
	rows := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(rows) != 2 || strings.Contains(string(data), "fixture output") {
		t.Fatal("expected two audit rows without response content")
	}
	for _, line := range rows {
		var row RequestAudit
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			t.Fatal(err)
		}
		if row.Sequence == 1 {
			if !row.Success || row.BillingCorrelationID != billingID || row.SemanticTTFTUS == nil || *row.SemanticTTFTUS < 0 ||
				row.SemanticAt == nil || row.SemanticAt.Before(start) || row.SemanticAt.After(row.CompletedAt) {
				t.Fatalf("missing or invalid semantic timing: %s", line)
			}
		} else if row.Sequence != 2 || row.Success || row.SemanticTTFTUS != nil || row.SemanticAt != nil {
			t.Fatalf("heartbeat/metadata incorrectly recorded as semantic output: %s", line)
		}
	}
}

func TestRequestAuditRejectsFinalWriteFailure(t *testing.T) {
	server := httptest.NewServer(syntheticHandler("fixture", 0, 0))
	defer server.Close()
	c := testConfig(server.URL)
	c.AuditEnabled, c.LocalRequests = true, 1
	// This small audit fits entirely in the writer buffer. A final flush
	// failure must still invalidate the run, even after a successful HTTP call.
	audit, err := os.CreateTemp(t.TempDir(), "closed-audit-")
	if err != nil {
		t.Fatal(err)
	}
	if err := audit.Close(); err != nil {
		t.Fatal(err)
	}
	payload, _ := makePayload(c, "", 32)
	r := runLoad(context.Background(), c, payload, []string{"fixture"}, "", "audit-fail", "synthetic_local", audit)
	if r.Summary.Succeeded != 1 || !r.Interrupted || r.Summary.Errors["audit_write_error"] != 1 {
		t.Fatalf("audit failure must invalidate the report without hiding HTTP success: %+v", r.Summary)
	}
}
