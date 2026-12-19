package main

import "time"

const maxSSEOverlapSeconds = 24 * 60 * 60

// Counts measures client-observed semantic SSE streams which were open, and
// ultimately completed successfully, for the entire UTC second [t,t+1).
// It excludes connection attempts, wait queues, heartbeats and short failures.
type SSEOverlapSeries struct {
	FirstEpochSecond int64   `json:"first_utc_epoch_second"`
	Counts           []int64 `json:"successful_sse_open_for_full_second"`
	Peak             int64   `json:"peak"`
	Truncated        bool    `json:"truncated,omitempty"`
}

type sseOverlapAccumulator struct {
	first int64
	delta []int64
}

func ceilUnixSecond(t time.Time) int64 {
	s := t.Unix()
	if t.Nanosecond() != 0 {
		s++
	}
	return s
}

func (a *sseOverlapAccumulator) add(firstOutput, terminal time.Time) {
	if firstOutput.IsZero() || terminal.IsZero() {
		return
	}
	lo := max(0, ceilUnixSecond(firstOutput)-a.first)
	hi := min(maxSSEOverlapSeconds, terminal.Unix()-a.first)
	if lo >= hi {
		return
	}
	if len(a.delta) <= int(hi) {
		a.delta = append(a.delta, make([]int64, int(hi)+1-len(a.delta))...)
	}
	a.delta[lo]++
	a.delta[hi]--
}

func (a *sseOverlapAccumulator) finish(finished time.Time) *SSEOverlapSeries {
	n := max(0, finished.Unix()-a.first)
	out := &SSEOverlapSeries{FirstEpochSecond: a.first, Counts: make([]int64, min(n, maxSSEOverlapSeconds)), Truncated: n > maxSSEOverlapSeconds}
	var active int64
	for i := range out.Counts {
		if i < len(a.delta) {
			active += a.delta[i]
		}
		out.Counts[i] = active
		out.Peak = max(out.Peak, active)
	}
	return out
}

func mergeSSEOverlap(a, b *SSEOverlapSeries) *SSEOverlapSeries {
	if a == nil || b == nil {
		return nil
	}
	first := max(a.FirstEpochSecond, b.FirstEpochSecond)
	end := min(a.FirstEpochSecond+int64(len(a.Counts)), b.FirstEpochSecond+int64(len(b.Counts)))
	out := &SSEOverlapSeries{FirstEpochSecond: first, Counts: make([]int64, max(0, end-first)), Truncated: a.Truncated || b.Truncated}
	for i := range out.Counts {
		at := first + int64(i)
		n := a.Counts[at-a.FirstEpochSecond] + b.Counts[at-b.FirstEpochSecond]
		out.Counts[i] = n
		out.Peak = max(out.Peak, n)
	}
	return out
}
