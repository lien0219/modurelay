package main

import (
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"runtime"
	"time"
)

const reportVersion = 1

var measurementNames = []string{"response_headers", "first_body_byte", "semantic_ttft", "latency", "successful_latency"}

type Config struct {
	BaseURL             string        `json:"base_url"`
	Endpoint            string        `json:"endpoint"`
	Model               string        `json:"model"`
	Stream              bool          `json:"stream"`
	Concurrency         int           `json:"cluster_concurrency"`
	Requests            uint64        `json:"cluster_requests"`
	Duration            time.Duration `json:"duration_ns"`
	Ramp                time.Duration `json:"ramp_ns"`
	Rate                float64       `json:"cluster_starts_per_second"`
	Shards              int           `json:"shards"`
	ShardIndex          int           `json:"shard_index"`
	LocalConcurrency    int           `json:"local_concurrency"`
	LocalRequests       uint64        `json:"local_requests"`
	MaxLocalConcurrency int           `json:"max_local_concurrency"`
	Timeout             time.Duration `json:"request_timeout_ns"`
	MaxResponseBytes    int64         `json:"max_response_bytes"`
	MaxEventBytes       int           `json:"max_sse_event_bytes"`
	BufferBudgetBytes   int64         `json:"generator_body_buffer_budget_bytes"`
	PayloadSHA256       string        `json:"payload_sha256"`
	AuditEnabled        bool          `json:"request_audit_enabled"`
	EnvironmentLabel    string        `json:"environment_label"`
	APIKeyPoolSize      int           `json:"api_key_pool_size"`
	MetricsTargets      []string      `json:"metrics_targets"`
	StartAt             time.Time     `json:"scheduled_start_at,omitempty"`
	DrainFile           string        `json:"-"` // local control path, never shared in reports
}

type Generator struct {
	OS                 string `json:"os"`
	Arch               string `json:"arch"`
	GoVersion          string `json:"go_version"`
	LogicalCPUs        int    `json:"logical_cpus"`
	GoMaxProcs         int    `json:"gomaxprocs"`
	GoroutinesBefore   int    `json:"goroutines_before"`
	GoroutinesPeak     int    `json:"goroutines_peak_sampled"`
	GoroutinesAfter    int    `json:"goroutines_after"`
	HeapBeforeBytes    uint64 `json:"heap_before_bytes"`
	HeapPeakBytes      uint64 `json:"heap_peak_bytes_sampled"`
	HeapAfterBytes     uint64 `json:"heap_after_bytes"`
	SamplingIntervalMS int    `json:"sampling_interval_ms"`
	CPUUsage           string `json:"cpu_usage"`
}

type Summary struct {
	Attempted            uint64                  `json:"attempted"`
	Succeeded            uint64                  `json:"succeeded"`
	Failed               uint64                  `json:"failed"`
	ErrorRate            float64                 `json:"error_rate"`
	SuccessfulQPS        float64                 `json:"successful_qps"`
	Bytes                int64                   `json:"response_body_bytes"`
	PeakInFlight         int64                   `json:"peak_in_flight"`
	PeakIsUpperBound     bool                    `json:"peak_in_flight_is_upper_bound"`
	Errors               map[string]uint64       `json:"errors"`
	HTTPStatuses         map[string]uint64       `json:"http_statuses"`
	HTTPProtocols        map[string]uint64       `json:"http_protocols"`
	Latency              map[string]Distribution `json:"latency_ms"`
	InternalUpstreamTTFT string                  `json:"internal_upstream_ttft"`
	DisplayedTTFT        string                  `json:"displayed_ttft"`
}

type Report struct {
	Version         int                  `json:"schema_version"`
	RunID           string               `json:"run_id"`
	Evidence        string               `json:"evidence"`
	Config          Config               `json:"config"`
	StartedAt       time.Time            `json:"started_at"`
	FinishedAt      time.Time            `json:"finished_at"`
	ElapsedSeconds  float64              `json:"elapsed_seconds"`
	Interrupted     bool                 `json:"interrupted"`
	StopReason      string               `json:"stop_reason,omitempty"`
	MergedShards    []int                `json:"merged_shards,omitempty"`
	Summary         Summary              `json:"summary"`
	SSEOverlap      *SSEOverlapSeries    `json:"sse_overlap,omitempty"`
	Histograms      map[string]Histogram `json:"histograms"`
	Generator       Generator            `json:"generator"`
	ShardGenerators map[int]Generator    `json:"shard_generators,omitempty"`
	Metrics         []MetricPair         `json:"metrics"`
	BillingAudit    string               `json:"billing_integrity"`
	Capacity        string               `json:"capacity_verification"`
}

func newReport(c Config, runID, evidence string) Report {
	r := Report{Version: reportVersion, RunID: runID, Evidence: evidence, Config: c,
		Histograms: make(map[string]Histogram), BillingAudit: "unknown_external_database_audit_required",
		Capacity: "unverified_at_target_scale"}
	r.Summary = Summary{Errors: make(map[string]uint64), HTTPStatuses: make(map[string]uint64),
		HTTPProtocols: make(map[string]uint64), Latency: make(map[string]Distribution),
		InternalUpstreamTTFT: "not_measured", DisplayedTTFT: "not_measured"}
	for _, name := range measurementNames {
		r.Histograms[name] = newHistogram()
	}
	r.Generator = Generator{OS: runtime.GOOS, Arch: runtime.GOARCH, GoVersion: runtime.Version(),
		LogicalCPUs: runtime.NumCPU(), GoMaxProcs: runtime.GOMAXPROCS(0), SamplingIntervalMS: 100,
		CPUUsage: "unavailable_collect_generator_host_metrics_separately"}
	return r
}

func (r *Report) finalize() {
	r.ElapsedSeconds = r.FinishedAt.Sub(r.StartedAt).Seconds()
	if r.ElapsedSeconds > 0 {
		r.Summary.SuccessfulQPS = float64(r.Summary.Succeeded) / r.ElapsedSeconds
	}
	if r.Summary.Attempted > 0 {
		r.Summary.ErrorRate = float64(r.Summary.Failed) / float64(r.Summary.Attempted)
	}
	for name, histogram := range r.Histograms {
		r.Summary.Latency[name] = histogram.distribution()
	}
}

func writeJSON(path string, value any) error {
	if path == "" || path == "-" {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(value)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return errors.New("cannot_create_output_use_a_new_path")
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	if err := enc.Encode(value); err != nil {
		return errors.New("cannot_write_output")
	}
	return f.Sync()
}

func readReport(path string) (Report, error) {
	var r Report
	f, err := os.Open(path)
	if err != nil {
		return r, errors.New("cannot_open_report")
	}
	defer f.Close()
	decoder := json.NewDecoder(io.LimitReader(f, 16<<20))
	if decoder.Decode(&r) != nil || r.Version != reportVersion {
		return r, errors.New("invalid_report_or_schema")
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return r, errors.New("report_must_contain_one_json_object")
	}
	if len(r.Histograms) != len(measurementNames) {
		return r, errors.New("invalid_report_histogram_set")
	}
	for _, name := range measurementNames {
		h, ok := r.Histograms[name]
		if !ok || len(h.Bins) != histogramBuckets {
			return r, errors.New("invalid_report_histogram")
		}
		var count uint64
		for _, n := range h.Bins {
			if n > ^uint64(0)-count {
				return r, errors.New("invalid_report_count_overflow")
			}
			count += n
		}
		if count != h.Count || math.IsNaN(h.SumMS) || math.IsInf(h.SumMS, 0) || h.SumMS < 0 || h.MaxMS < 0 {
			return r, errors.New("invalid_report_histogram_counts")
		}
	}
	if r.RunID == "" || r.FinishedAt.Before(r.StartedAt) || r.Summary.Succeeded > ^uint64(0)-r.Summary.Failed ||
		r.Summary.Attempted != r.Summary.Succeeded+r.Summary.Failed ||
		r.Histograms["latency"].Count != r.Summary.Attempted || r.Histograms["successful_latency"].Count != r.Summary.Succeeded ||
		r.Histograms["semantic_ttft"].Count > r.Summary.Attempted || r.Config.Shards < 1 || r.Config.Shards > 10000 ||
		(r.Config.ShardIndex >= 0 && r.Config.ShardIndex >= r.Config.Shards) {
		return r, errors.New("invalid_report_summary_or_window")
	}
	if o := r.SSEOverlap; o != nil {
		if !r.Config.Stream || len(o.Counts) > maxSSEOverlapSeconds || o.FirstEpochSecond < ceilUnixSecond(r.StartedAt) ||
			(len(o.Counts) > 0 && (o.FirstEpochSecond > r.FinishedAt.Unix() || int64(len(o.Counts)) > r.FinishedAt.Unix()-o.FirstEpochSecond)) {
			return r, errors.New("invalid_sse_overlap_window")
		}
		o.Peak = 0
		limit := r.Config.LocalConcurrency
		if r.Config.ShardIndex < 0 {
			limit = r.Config.Concurrency
		}
		for _, n := range o.Counts {
			if n < 0 || n > int64(limit) || uint64(n) > r.Summary.Succeeded {
				return r, errors.New("invalid_sse_overlap_counts")
			}
			o.Peak = max(o.Peak, n)
		}
	}
	r.finalize() // Derive rates/quantiles from evidence, never trust saved summaries.
	return r, nil
}
