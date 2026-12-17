package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSSEOverlapCountsOnlyCompleteClockSeconds(t *testing.T) {
	base := time.Unix(10000, 0)
	a := &sseOverlapAccumulator{first: base.Unix()}
	a.add(base.Add(100*time.Millisecond), base.Add(3800*time.Millisecond))
	a.add(base.Add(1800*time.Millisecond), base.Add(4200*time.Millisecond))
	a.add(base.Add(4100*time.Millisecond), base.Add(4700*time.Millisecond)) // no full second
	series := a.finish(base.Add(6 * time.Second))
	want := []int64{0, 1, 2, 1, 0, 0}
	if len(series.Counts) != len(want) {
		t.Fatalf("wrong window %+v", series)
	}
	for i, n := range series.Counts {
		if n != want[i] {
			t.Fatalf("second %d: %d want %d", i, n, want[i])
		}
	}
	if series.Peak != 2 {
		t.Fatalf("peak=%d", series.Peak)
	}
}

func TestSSEOverlapMergeDoesNotSumNoncoincidentPeaks(t *testing.T) {
	a := &SSEOverlapSeries{FirstEpochSecond: 100, Counts: []int64{1, 9, 1, 1}, Peak: 9}
	b := &SSEOverlapSeries{FirstEpochSecond: 101, Counts: []int64{1, 9, 1, 1}, Peak: 9}
	out := mergeSSEOverlap(a, b)
	if out.FirstEpochSecond != 101 || len(out.Counts) != 3 || out.Peak != 10 {
		t.Fatalf("misaligned overlap: %+v", out)
	}
	if mergeSSEOverlap(a, nil) != nil {
		t.Fatal("a missing shard must not fabricate cluster evidence")
	}
}

func TestSSEOverlapMergedReportRoundTrip(t *testing.T) {
	a, b := fixedReport("one-run", time.Second, 100), fixedReport("one-run", time.Second, 100)
	start := time.Unix(10000, 0).UTC()
	for i, r := range []*Report{&a, &b} {
		r.Config.Stream = true
		r.Config.Shards, r.Config.ShardIndex, r.Config.Concurrency, r.Config.LocalConcurrency = 2, i, 20, 10
		r.StartedAt, r.FinishedAt = start, start.Add(5*time.Second)
		r.SSEOverlap = &SSEOverlapSeries{FirstEpochSecond: start.Unix(), Counts: []int64{0, 3, 4, 1}, Peak: 4}
	}
	m, err := mergeReports([]Report{a, b})
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "merged.json")
	if err := writeJSON(p, m); err != nil {
		t.Fatal(err)
	}
	saved, err := readReport(p)
	if err != nil {
		t.Fatal(err)
	}
	if saved.SSEOverlap.Peak != 8 || !saved.Summary.PeakIsUpperBound {
		t.Fatalf("wrong evidence %+v", saved.SSEOverlap)
	}
}

func TestSSEOverlapPassesFirstTerminalTimeOnly(t *testing.T) {
	valid := `data: {"choices":[{"delta":{"content":"a"},"finish_reason":null}]}` + "\n\n" +
		`data: {"choices":[{"delta":{},"finish_reason":"stop"}]}` + "\n\n" + "data: [DONE]\n\n"
	var events []string
	code := readSSEWithTerminal(strings.NewReader(valid), 8192, func() { events = append(events, "output") }, func() { events = append(events, "terminal") })
	if code != "" || strings.Join(events, ",") != "output,terminal" {
		t.Fatalf("code %q, events %v", code, events)
	}
}
