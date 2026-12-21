package service

import (
	"fmt"
	"strings"
	"sync/atomic"
	"time"
)

// DurableBalanceAdmissionPhase describes a fixed set of instance-local timing
// samples. It must never be derived from a user, wallet or request ID.
type DurableBalanceAdmissionPhase uint8

const (
	durableBalanceEligibilityQueue DurableBalanceAdmissionPhase = iota
	durableBalanceHoldQueue
	durableBalanceLocalSQLWait
	durableBalanceEligibilityRead
	DurableBalanceBegin
	DurableBalanceLock
	DurableBalanceWrite
	DurableBalanceCommit
	DurableBalanceRelease
	durableBalanceDispatchQueue
	durableBalanceAdmissionPhaseCount
)

var durableBalancePhaseNames = [durableBalanceAdmissionPhaseCount]string{
	durableBalanceEligibilityQueue: "eligibility_queue",
	durableBalanceHoldQueue:        "reserve_queue",
	durableBalanceLocalSQLWait:     "sql_permit_wait",
	durableBalanceEligibilityRead:  "eligibility_read",
	DurableBalanceBegin:            "pg_acquire_and_begin",
	DurableBalanceLock:             "pg_wallet_lock",
	DurableBalanceWrite:            "pg_write",
	DurableBalanceCommit:           "pg_commit",
	DurableBalanceRelease:          "pg_release",
	durableBalanceDispatchQueue:    "dispatch_queue",
}

var durableBalanceTimingBounds = [...]time.Duration{
	time.Millisecond, 2 * time.Millisecond, 5 * time.Millisecond, 10 * time.Millisecond,
	20 * time.Millisecond, 50 * time.Millisecond, 100 * time.Millisecond, 150 * time.Millisecond,
	250 * time.Millisecond, 500 * time.Millisecond, time.Second, 2 * time.Second,
}

type durableBalanceTiming struct {
	hits  [len(durableBalanceTimingBounds) + 1]atomic.Uint64
	nanos atomic.Uint64
}

var durableBalanceTimings [durableBalanceAdmissionPhaseCount]durableBalanceTiming

func (h *durableBalanceTiming) observe(elapsed time.Duration) {
	i := 0
	for i < len(durableBalanceTimingBounds) && elapsed > durableBalanceTimingBounds[i] {
		i++
	}
	h.nanos.Add(uint64(elapsed))
	h.hits[i].Add(1)
}

// ObserveDurableBalanceAdmission records one sample per phase, not per SQL
// item. Begin includes pool checkout and connection startup;
// compare it with the primary pool's own wait-only counters.
func ObserveDurableBalanceAdmission(phase DurableBalanceAdmissionPhase, elapsed time.Duration) {
	if phase < durableBalanceAdmissionPhaseCount && elapsed >= 0 {
		durableBalanceTimings[phase].observe(elapsed)
	}
}

func (h *durableBalanceTiming) write(out *strings.Builder, name, phase string) {
	var count uint64
	for i, bound := range durableBalanceTimingBounds {
		count += h.hits[i].Load()
		fmt.Fprintf(out, "%s_bucket{phase=%q,le=%q} %d\n", name, phase,
			fmt.Sprint(bound.Seconds()), count)
	}
	count += h.hits[len(durableBalanceTimingBounds)].Load()
	fmt.Fprintf(out, "%s_bucket{phase=%q,le=\"+Inf\"} %d\n", name, phase, count)
	fmt.Fprintf(out, "%s_count{phase=%q} %d\n", name, phase, count)
	fmt.Fprintf(out, "%s_sum{phase=%q} %.12g\n", name, phase, float64(h.nanos.Load())/float64(time.Second))
}

// WriteDurableBalanceAdmissionMetrics exposes bounded cause and latency series
// without querying storage, for the authenticated instance metrics endpoint.
func WriteDurableBalanceAdmissionMetrics(out *strings.Builder) {
	const timing = "modurelay_billing_inflight_admission_phase_duration_seconds"
	fmt.Fprintf(out, "# HELP %s Instance wallet admission timing by phase; queue phases count requests, SQL phases count operations.\n# TYPE %s histogram\n", timing, timing)
	for phase := range durableBalanceTimings {
		durableBalanceTimings[phase].write(out, timing, durableBalancePhaseNames[phase])
	}
	const rejections = "modurelay_billing_inflight_batch_queue_rejections_total"
	fmt.Fprintf(out, "# HELP %s Instance wallet batch queue refusals by stage and cause.\n# TYPE %s counter\n", rejections, rejections)
	stages := [...]string{"eligibility", "reserve"}
	for i, stage := range stages {
		c := &billingInflightCounters.batchQueues[i]
		fmt.Fprintf(out, "%s{stage=%q,cause=\"full\"} %d\n", rejections, stage, c.full.Load())
		fmt.Fprintf(out, "%s{stage=%q,cause=\"timeout\"} %d\n", rejections, stage, c.timeout.Load())
	}
	const withdrawn = "modurelay_billing_inflight_batch_queue_withdrawn_total"
	fmt.Fprintf(out, "# HELP %s Pending wallet jobs removed before their turn after cancellation or timeout.\n# TYPE %s counter\n", withdrawn, withdrawn)
	for i, stage := range stages {
		fmt.Fprintf(out, "%s{stage=%q} %d\n", withdrawn, stage, billingInflightCounters.batchQueues[i].withdrawn.Load())
	}
}
