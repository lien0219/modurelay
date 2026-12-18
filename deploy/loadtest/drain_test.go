package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func drainFixtureArgs(base, marker, audit, out string) []string {
	return []string{"--base-url", base, "--endpoint", "/v1/responses", "--model", "fixture",
		"--concurrency", "2", "--requests", "6", "--timeout", "4s", "--duration", "5s",
		"--run-id", "drain-fixture", "--drain-file", marker, "--audit-log", audit, "--out", out}
}

func readDrainFixture(t *testing.T, path string) (Report, string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var r struct {
		Report
		Reason string `json:"stop_reason"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	return r.Report, r.Reason
}

func TestRunCommandDrainFileKeepsAcceptedSSEAndAudit(t *testing.T) {
	t.Setenv("LOADTEST_API_KEY", "fixture")
	var hits atomic.Int32
	arrived := make(chan struct{}, 2)
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		if n > 2 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("X-Request-ID", r.Header.Get("X-Request-ID"))
		w.Header().Set("X-Client-Request-ID", fmt.Sprintf("12121212-1212-4912-8912-%012d", n))
		fmt.Fprint(w, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"ok\"}\n\n")
		w.(http.Flusher).Flush()
		arrived <- struct{}{}
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		fmt.Fprint(w, "data: {\"type\":\"response.completed\"}\n\n")
	}))
	defer server.Close()
	dir := t.TempDir()
	marker, audit, out := filepath.Join(dir, "stop"), filepath.Join(dir, "audit.ndjson"), filepath.Join(dir, "out.json")
	done := make(chan error, 1)
	go func() { done <- runCommand(drainFixtureArgs(server.URL, marker, audit, out)) }()
	for range 2 {
		select {
		case <-arrived:
		case err := <-done:
			close(release)
			t.Fatalf("run ended before the in-flight streams were established: %v", err)
		case <-time.After(3 * time.Second):
			close(release)
			t.Fatal("did not start the two fixture streams")
		}
	}
	if err := os.WriteFile(marker, nil, 0600); err != nil {
		close(release)
		t.Fatal(err)
	}
	// Give the cross-platform file watcher several polling intervals while
	// both streams remain in progress. It must not close either request.
	select {
	case err := <-done:
		close(release)
		t.Fatalf("drain cancelled accepted streams: %v", err)
	case <-time.After(450 * time.Millisecond):
	}
	close(release)
	select {
	case err := <-done:
		if !errors.Is(err, errAlreadyReported) {
			t.Fatalf("a planned run stopped early must exit nonzero after writing evidence: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("run did not finish after the accepted streams completed")
	}
	r, reason := readDrainFixture(t, out)
	if hits.Load() != 2 || r.Summary.Attempted != 2 || r.Summary.Succeeded != 2 || r.Summary.Failed != 0 || !r.Interrupted || reason != "drain_requested" {
		t.Fatalf("unexpected drain accounting: hits=%d summary=%+v interrupted=%v reason=%q", hits.Load(), r.Summary, r.Interrupted, reason)
	}
	f, err := os.Open(audit)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows := bufio.NewScanner(f)
	seen := map[string]bool{}
	for rows.Scan() {
		var entry RequestAudit
		if err := json.Unmarshal(rows.Bytes(), &entry); err != nil || !entry.Success || entry.HTTPStatus != 200 || entry.BillingCorrelationID == "" || seen[entry.BillingCorrelationID] {
			t.Fatalf("accepted stream is missing its own successful billing receipt: %+v, %v", entry, err)
		}
		seen[entry.BillingCorrelationID] = true
	}
	if err := rows.Err(); err != nil || len(seen) != 2 {
		t.Fatalf("incomplete drain receipts: %d, %v", len(seen), err)
	}
}

func TestRunCommandExistingDrainMarkerNeverDispatches(t *testing.T) {
	t.Setenv("LOADTEST_API_KEY", "fixture")
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()
	dir := t.TempDir()
	marker, audit, out := filepath.Join(dir, "stop"), filepath.Join(dir, "audit.ndjson"), filepath.Join(dir, "out.json")
	if err := os.WriteFile(marker, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := runCommand(drainFixtureArgs(server.URL, marker, audit, out)); !errors.Is(err, errAlreadyReported) {
		t.Fatalf("wanted stopped evidence, got %v", err)
	}
	r, reason := readDrainFixture(t, out)
	if hits.Load() != 0 || r.Summary.Attempted != 0 || !r.Interrupted || reason != "drain_requested" {
		t.Fatalf("pre-existing marker admitted a request or lost stop reason: hits=%d interrupted=%v reason=%q", hits.Load(), r.Interrupted, reason)
	}
}
