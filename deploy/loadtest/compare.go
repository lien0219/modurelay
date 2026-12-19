package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"reflect"
	"sort"
	"time"
)

func comparableConfig(c Config) Config {
	c.ShardIndex, c.LocalConcurrency, c.LocalRequests = 0, 0, 0
	c.StartAt = time.Time{}
	return c
}

func sameEnvironment(a, b Generator) bool {
	return a.OS == b.OS && a.Arch == b.Arch && a.GoVersion == b.GoVersion &&
		a.LogicalCPUs == b.LogicalCPUs && a.GoMaxProcs == b.GoMaxProcs
}

func mergeReports(reports []Report) (Report, error) {
	return mergeRead(len(reports), func(i int) (Report, error) { return reports[i], nil })
}

func mergeRead(count int, next func(int) (Report, error)) (Report, error) {
	if count == 0 || count > 10000 {
		return Report{}, errors.New("at_least_one_shard_required")
	}
	first, err := next(0)
	if err != nil {
		return Report{}, err
	}
	if count != first.Config.Shards {
		return Report{}, errors.New("all_shards_required")
	}
	workloadConfig := func(c Config) Config { c = comparableConfig(c); c.MetricsTargets = nil; return c }
	merged := newReport(first.Config, first.RunID, first.Evidence)
	merged.Config.ShardIndex, merged.Config.LocalConcurrency, merged.Config.LocalRequests = -1, 0, 0
	merged.Config.MetricsTargets = nil
	merged.ShardGenerators = make(map[int]Generator)
	merged.StartedAt, merged.FinishedAt = first.StartedAt, first.FinishedAt
	lastStart := first.StartedAt
	for i := 0; i < count; i++ {
		r := first
		if i > 0 {
			r, err = next(i)
			if err != nil {
				return Report{}, err
			}
		}
		if r.RunID != first.RunID || r.Evidence != first.Evidence || !reflect.DeepEqual(workloadConfig(r.Config), workloadConfig(first.Config)) ||
			r.Config.StartAt != first.Config.StartAt || r.Config.ShardIndex < 0 || len(r.MergedShards) > 0 {
			return Report{}, errors.New("incompatible_or_already_merged_shards")
		}
		if _, duplicate := merged.ShardGenerators[r.Config.ShardIndex]; duplicate {
			return Report{}, errors.New("duplicate_shard")
		}
		merged.ShardGenerators[r.Config.ShardIndex] = r.Generator
		for _, target := range r.Config.MetricsTargets {
			merged.Config.MetricsTargets = append(merged.Config.MetricsTargets, fmt.Sprintf("shard:%d@%s", r.Config.ShardIndex, target))
		}
		merged.MergedShards = append(merged.MergedShards, r.Config.ShardIndex)
		if r.StartedAt.Before(merged.StartedAt) {
			merged.StartedAt = r.StartedAt
		}
		if r.StartedAt.After(lastStart) {
			lastStart = r.StartedAt
		}
		if r.FinishedAt.After(merged.FinishedAt) {
			merged.FinishedAt = r.FinishedAt
		}
		merged.Interrupted = merged.Interrupted || r.Interrupted
		merged.Summary.Attempted += r.Summary.Attempted
		merged.Summary.Succeeded += r.Summary.Succeeded
		merged.Summary.Failed += r.Summary.Failed
		merged.Summary.Bytes += r.Summary.Bytes
		merged.Summary.PeakInFlight += r.Summary.PeakInFlight
		if i == 0 {
			merged.SSEOverlap = r.SSEOverlap
		} else {
			merged.SSEOverlap = mergeSSEOverlap(merged.SSEOverlap, r.SSEOverlap)
		}
		for name, count := range r.Summary.Errors {
			merged.Summary.Errors[name] += count
		}
		for name, count := range r.Summary.HTTPStatuses {
			merged.Summary.HTTPStatuses[name] += count
		}
		for name, count := range r.Summary.HTTPProtocols {
			merged.Summary.HTTPProtocols[name] += count
		}
		for name, h := range r.Histograms {
			v := merged.Histograms[name]
			v.merge(h)
			merged.Histograms[name] = v
		}
		if len(merged.Metrics)+len(r.Metrics) > 64 {
			return Report{}, errors.New("too_many_merged_metrics_snapshots_use_external_timeseries_for_fleet")
		}
		merged.Metrics = append(merged.Metrics, r.Metrics...)
	}
	if lastStart.Sub(merged.StartedAt) > time.Second {
		return Report{}, errors.New("generator_start_skew_exceeds_one_second_use_shared_start_at")
	}
	sort.Ints(merged.MergedShards)
	sort.Strings(merged.Config.MetricsTargets)
	merged.Summary.PeakIsUpperBound = true // Per-generator peaks need not coincide.
	merged.Generator = Generator{OS: "distributed_see_shard_generators", CPUUsage: "unavailable_collect_generator_host_metrics_separately"}
	merged.finalize()
	return merged, nil
}

func mergeCommand(args []string) error {
	f := newFlags("merge")
	var files stringList
	f.Var(&files, "in", "shard report (repeat)")
	out := f.String("out", "-", "new merged report")
	if err := f.Parse(args); err != nil || f.NArg() != 0 {
		return errors.New("invalid_merge_arguments")
	}
	// Read one shard at a time, so histogram memory does not grow with shards.
	merged, err := mergeRead(len(files), func(i int) (Report, error) { return readReport(files[i]) })
	if err != nil {
		return err
	}
	return writeJSON(*out, merged)
}

type Gate struct {
	Status      string   `json:"status"`
	Baseline    float64  `json:"baseline,omitempty"`
	Candidate   float64  `json:"candidate,omitempty"`
	Change      *float64 `json:"fractional_change,omitempty"`
	Explanation string   `json:"explanation"`
}

type Comparison struct {
	Version          int             `json:"schema_version"`
	BaselineRunID    string          `json:"baseline_run_id"`
	CandidateRunID   string          `json:"candidate_run_id"`
	Configuration    string          `json:"configuration"`
	Performance      string          `json:"performance_status"`
	Gates            map[string]Gate `json:"gates"`
	BillingIntegrity string          `json:"billing_integrity"`
	ProductionReady  string          `json:"production_readiness"`
	Capacity         string          `json:"capacity_verification"`
	ExternalMetrics  string          `json:"external_resource_budget_verification"`
}

func latencyGate(b, c Histogram, minSamples uint64) Gate {
	if b.Count < minSamples || c.Count < minSamples {
		return Gate{Status: "unknown", Explanation: "insufficient_samples_for_p99_gate"}
	}
	bq, cq := b.quantile(.99), c.quantile(.99)
	g := Gate{Baseline: bq.UpperMS, Candidate: cq.UpperMS,
		Explanation: "pass_only_when_candidate_upper_bound_is_at_most_baseline_lower_bound_times_1_01"}
	if bq.UpperMS > 0 {
		delta := cq.UpperMS/bq.UpperMS - 1
		g.Change = &delta
	}
	switch {
	case bq.LowerMS > 0 && cq.UpperMS <= bq.LowerMS*1.01:
		g.Status = "pass"
	case cq.LowerMS > bq.UpperMS*1.01:
		g.Status = "fail"
	default:
		g.Status = "inconclusive"
		g.Explanation = "histogram_bounds_overlap_one_percent_threshold"
	}
	return g
}

func compareReports(b, c Report, minSamples uint64) Comparison {
	result := Comparison{Version: reportVersion, BaselineRunID: b.RunID, CandidateRunID: c.RunID,
		Configuration: "same", Performance: "pass", Gates: make(map[string]Gate),
		BillingIntegrity: "unknown_external_database_audit_required", ProductionReady: "unverified",
		Capacity: "unverified_at_target_scale", ExternalMetrics: "manual_timeseries_review_required_cpu_memory_db_redis_pools"}
	if b.Evidence == "authenticated_gateway" && b.RunID == c.RunID {
		result.Performance = "unknown"
		result.Gates["independent_runs"] = Gate{Status: "unknown", Explanation: "real_baseline_and_candidate_require_distinct_run_ids"}
		return result
	}
	if !reflect.DeepEqual(comparableConfig(b.Config), comparableConfig(c.Config)) || b.Evidence != c.Evidence ||
		!sameEnvironment(b.Generator, c.Generator) || !reflect.DeepEqual(b.MergedShards, c.MergedShards) {
		result.Configuration, result.Performance = "different", "unknown"
		result.Gates["same_configuration"] = Gate{Status: "unknown", Explanation: "rerun_with_identical_workload_target_sharding_and_generator_environment"}
		return result
	}
	if len(b.MergedShards) > 0 {
		for shard, bg := range b.ShardGenerators {
			cg, ok := c.ShardGenerators[shard]
			if !ok || !sameEnvironment(bg, cg) {
				result.Configuration, result.Performance = "different", "unknown"
				result.Gates["same_configuration"] = Gate{Status: "unknown", Explanation: "generator_shard_environment_changed"}
				return result
			}
		}
	}
	throughput := Gate{Status: "unknown", Baseline: b.Summary.SuccessfulQPS, Candidate: c.Summary.SuccessfulQPS,
		Explanation: "successful_qps_must_be_at_least_0_99_of_baseline"}
	if b.Summary.SuccessfulQPS > 0 && b.Summary.Attempted >= minSamples && c.Summary.Attempted >= minSamples {
		delta := c.Summary.SuccessfulQPS/b.Summary.SuccessfulQPS - 1
		throughput.Change = &delta
		throughput.Status = "pass"
		if delta < -.01-1e-12 {
			throughput.Status = "fail"
		}
	}
	result.Gates["successful_qps"] = throughput
	result.Gates["api_p99"] = latencyGate(b.Histograms["latency"], c.Histograms["latency"], minSamples)
	if c.Config.Stream {
		result.Gates["semantic_sse_ttft_p99"] = latencyGate(b.Histograms["semantic_ttft"], c.Histograms["semantic_ttft"], minSamples)
	} else {
		result.Gates["nonstream_p99"] = latencyGate(b.Histograms["successful_latency"], c.Histograms["successful_latency"], minSamples)
	}
	result.Gates["request_errors"] = Gate{Status: "pass", Explanation: "baseline_and_candidate_must_have_zero_errors_and_no_interruption"}
	if b.Interrupted || c.Interrupted || b.Summary.Failed > 0 || c.Summary.Failed > 0 || len(b.Summary.Errors) > 0 || len(c.Summary.Errors) > 0 {
		result.Gates["request_errors"] = Gate{Status: "fail", Explanation: "errors_or_interruption_require_investigation_and_billing_audit"}
	}
	for _, g := range result.Gates {
		if g.Status == "fail" {
			result.Performance = "fail"
			break
		}
		if g.Status != "pass" {
			result.Performance = "unknown"
		}
	}
	if b.Evidence != "authenticated_gateway" || c.Evidence != "authenticated_gateway" {
		result.ProductionReady = "synthetic_only_no_gateway_or_billing_capacity_evidence"
	}
	return result
}

type BillingAudit struct {
	Version               int               `json:"schema_version"`
	BaselineRunID         string            `json:"baseline_run_id"`
	CandidateRunID        string            `json:"candidate_run_id"`
	Status                string            `json:"status"`
	BaselineAudited       uint64            `json:"baseline_requests_audited"`
	CandidateAudited      uint64            `json:"candidate_requests_audited"`
	CoverageComplete      bool              `json:"request_coverage_complete"`
	BalancesVerified      bool              `json:"balances_verified"`
	SubscriptionsVerified bool              `json:"subscriptions_verified"`
	ArchiveDedupVerified  bool              `json:"archive_dedup_verified"`
	Counters              map[string]uint64 `json:"counters"`
}

func verifyBillingAudit(path string, b, c Report) string {
	f, err := os.Open(path)
	if err != nil {
		return "unknown_cannot_open_billing_audit"
	}
	defer f.Close()
	var a BillingAudit
	if json.NewDecoder(io.LimitReader(f, 1<<20)).Decode(&a) != nil || a.Version != reportVersion ||
		a.BaselineRunID != b.RunID || a.CandidateRunID != c.RunID {
		return "unknown_invalid_or_mismatched_billing_audit"
	}
	if a.Status == "fail" {
		return "fail_external_database_audit"
	}
	if a.Status != "pass" || !a.CoverageComplete || !a.BalancesVerified || !a.SubscriptionsVerified || !a.ArchiveDedupVerified ||
		a.BaselineAudited != b.Summary.Attempted || a.CandidateAudited != c.Summary.Attempted {
		return "unknown_incomplete_billing_audit"
	}
	for _, key := range []string{"duplicate_debits", "missing_settlements", "amount_mismatches", "subscription_mismatches", "unresolved_run_recording_gaps"} {
		n, ok := a.Counters[key]
		if !ok {
			return "unknown_incomplete_billing_audit"
		}
		if n != 0 {
			return "fail_external_database_audit"
		}
	}
	return "pass_external_database_audit"
}

func compareCommand(args []string) error {
	f := newFlags("compare")
	baseline := f.String("baseline", "", "baseline JSON report")
	candidate := f.String("candidate", "", "candidate JSON report")
	out := f.String("out", "-", "comparison JSON")
	audit := f.String("billing-audit", "", "external read-only DB audit result")
	minSamples := f.Uint64("min-samples", 10000, "minimum samples per p99 distribution (at least 100)")
	if f.Parse(args) != nil || f.NArg() != 0 || *minSamples < 100 {
		return errors.New("invalid_compare_arguments_min_samples_at_least_100")
	}
	b, err := readReport(*baseline)
	if err != nil {
		return err
	}
	c, err := readReport(*candidate)
	if err != nil {
		return err
	}
	result := compareReports(b, c, *minSamples)
	if *audit != "" {
		result.BillingIntegrity = verifyBillingAudit(*audit, b, c)
	}
	if err := writeJSON(*out, result); err != nil {
		return err
	}
	// Performance plus an external audit still cannot prove scale, resource budgets,
	// statistical confidence, recovery safety or production readiness automatically.
	if result.Performance != "pass" || result.BillingIntegrity != "pass_external_database_audit" {
		return errAlreadyReported
	}
	if math.IsNaN(c.Summary.SuccessfulQPS) {
		return errors.New("invalid_throughput")
	}
	return nil
}
