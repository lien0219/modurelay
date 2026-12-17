package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func mixedCohortFixture(id string, first time.Time, counts []int64) Report {
	r := newReport(Config{BaseURL: "https://staging.example.invalid", Stream: true, Endpoint: "/v1/responses",
		EnvironmentLabel: "same-build-isolated-staging", Concurrency: 3, LocalConcurrency: 3, Shards: 1}, id, "authenticated_gateway")
	r.StartedAt = first.Add(-time.Second)
	r.FinishedAt = first.Add(time.Duration(len(counts)) * time.Second)
	r.SSEOverlap = &SSEOverlapSeries{FirstEpochSecond: first.Unix(), Counts: counts}
	r.Summary.Succeeded = 3
	r.Summary.Attempted = 3
	for _, name := range []string{"latency", "successful_latency"} {
		h := r.Histograms[name]
		for range 3 {
			h.observe(time.Second)
		}
		r.Histograms[name] = h
	}
	r.finalize()
	return r
}

func TestMixedSSEChecksEverySecondAgainstAllThreeThresholds(t *testing.T) {
	first := time.Unix(1000, 0).UTC()
	ordinary := mixedCohortFixture("ordinary", first, []int64{3, 2, 3, 3})
	hot := mixedCohortFixture("hot", first.Add(time.Second), []int64{3, 1, 2})
	result, err := checkMixedSSE(ordinary, hot, first.Add(time.Second), 3, 5, 3, 2)
	if err != nil || result.Status != "fail" || result.PassingSeconds != 1 || result.MinimumSite != 4 ||
		result.MinimumOrdinary != 2 || result.MinimumReserved != 1 || result.FirstBelowTarget == nil || !result.FirstBelowTarget.Equal(first.Add(time.Second)) {
		t.Fatalf("did not enforce all three minima over the same seconds: %+v (%v)", result, err)
	}
	result, err = checkMixedSSE(ordinary, hot, first.Add(3*time.Second), 1, 5, 3, 2)
	if err != nil || result.Status != "pass" || result.PassingSeconds != 1 || result.ProductionReady != "unverified" || result.BillingIntegrity == "pass" {
		t.Fatalf("observed client seconds are not an accounting or deployment signoff: %+v (%v)", result, err)
	}
}

func TestMixedSSERejectsIncompleteIncomparableAndSyntheticEvidence(t *testing.T) {
	first := time.Unix(1000, 0).UTC()
	for _, tc := range []struct {
		name, want string
		edit       func(*Report)
	}{
		{"no_overlap", "window_requires_complete", func(r *Report) { r.SSEOverlap.FirstEpochSecond += 3 }},
		{"partial_shards", "requires_all_distinct", func(r *Report) { r.Config.Shards = 2 }},
		{"duplicate_shards", "requires_all_distinct", func(r *Report) { r.Config.Shards = 2; r.Config.ShardIndex = -1; r.MergedShards = []int{0, 0} }},
		{"ramp", "window_requires_complete", func(r *Report) { r.Config.Ramp = 2 * time.Second }},
		{"truncated", "requires_complete_uninterrupted", func(r *Report) { r.SSEOverlap.Truncated = true }},
		{"interrupted", "requires_complete_uninterrupted", func(r *Report) { r.Interrupted = true }},
		{"synthetic", "requires_complete_uninterrupted", func(r *Report) { r.Evidence = "synthetic_in_process_fake_upstream" }},
		{"mislabeled_deploy", "requires_distinct_runs_for_the_same", func(r *Report) { r.Config.EnvironmentLabel = "different-build" }},
		{"same_cohort_twice", "requires_distinct_runs_for_the_same", func(r *Report) { r.RunID = "ordinary" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ordinary := mixedCohortFixture("ordinary", first, []int64{3, 3, 3})
			hot := mixedCohortFixture("hot", first, []int64{2, 2, 2})
			tc.edit(&hot)
			_, err := checkMixedSSE(ordinary, hot, first, 2, 5, 3, 2)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %s, got %v", tc.want, err)
			}
		})
	}
}

func TestMixedSSECommandEmitsFailedEvidenceAndNonzeroGate(t *testing.T) {
	day := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	root := t.TempDir()
	ordinary, hot, out := filepath.Join(root, "ordinary.json"), filepath.Join(root, "reserved.json"), filepath.Join(root, "check.json")
	if err := writeJSON(ordinary, mixedCohortFixture("ordinary", day, []int64{3, 3})); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(hot, mixedCohortFixture("hot", day, []int64{2, 1})); err != nil {
		t.Fatal(err)
	}
	args := []string{"--ordinary", ordinary, "--reserved", hot, "--window-start", day.Format(time.RFC3339), "--hold", "2s", "--site-min", "5", "--ordinary-min", "3", "--reserved-min", "2", "--out", out}
	if err := checkMixedSSECommand(args); !errors.Is(err, errAlreadyReported) {
		t.Fatalf("expected reported threshold failure: %v", err)
	}
	if err := checkMixedSSECommand(args); err == nil || errors.Is(err, errAlreadyReported) {
		t.Fatalf("existing evidence should not be overwritten: %v", err)
	}
}

func TestMixedSSECommandRequiresZeroErrorsOnlyWhenRequested(t *testing.T) {
	first := time.Unix(1000, 0).UTC()
	root := t.TempDir()
	ordinary := mixedCohortFixture("ordinary", first, []int64{3, 3})
	ordinary.Summary.Attempted++
	ordinary.Summary.Failed++
	ordinary.Summary.Errors["http_error"] = 1
	ordinary.Summary.HTTPStatuses["429"] = 1
	h := ordinary.Histograms["latency"]
	h.observe(time.Second)
	ordinary.Histograms["latency"] = h
	ordinaryPath := filepath.Join(root, "ordinary.json")
	hotPath := filepath.Join(root, "hot.json")
	if err := writeJSON(ordinaryPath, ordinary); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(hotPath, mixedCohortFixture("hot", first, []int64{2, 2})); err != nil {
		t.Fatal(err)
	}
	args := []string{"--ordinary", ordinaryPath, "--reserved", hotPath, "--window-start", first.Format(time.RFC3339), "--hold", "2s", "--site-min", "5", "--ordinary-min", "3", "--reserved-min", "2"}
	if err := checkMixedSSECommand(append(args, "--out", filepath.Join(root, "overlap.json"))); err != nil {
		t.Fatalf("overlap-only compatibility changed: %v", err)
	}
	out := filepath.Join(root, "strict.json")
	if err := checkMixedSSECommand(append(args, "--out", out, "--require-no-errors")); !errors.Is(err, errAlreadyReported) {
		t.Fatalf("must emit a failed error gate despite passing overlap: %v", err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var evidence struct {
		Overlap  string `json:"client_overlap_status"`
		Errors   string `json:"full_run_request_error_gate"`
		Ordinary struct {
			HTTP429 uint64 `json:"http_429"`
		} `json:"ordinary_full_run"`
	}
	if err := json.Unmarshal(data, &evidence); err != nil {
		t.Fatal(err)
	}
	if evidence.Overlap != "pass" || evidence.Errors != "fail" || evidence.Ordinary.HTTP429 != 1 {
		t.Fatalf("distinct overlap/request evidence missing: %s", data)
	}
}
