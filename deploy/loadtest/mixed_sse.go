package main

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

type MixedSSECheck struct {
	Version          int                    `json:"schema_version"`
	Status           string                 `json:"client_overlap_status"`
	OrdinaryRunID    string                 `json:"ordinary_run_id"`
	ReservedRunID    string                 `json:"reserved_run_id"`
	WindowStart      time.Time              `json:"window_start_utc"`
	WindowEnd        time.Time              `json:"window_end_utc_exclusive"`
	ObservedSeconds  int64                  `json:"observed_seconds"`
	PassingSeconds   int64                  `json:"seconds_meeting_all_thresholds"`
	RequiredSite     int64                  `json:"required_site_in_flight"`
	RequiredOrdinary int64                  `json:"required_ordinary_in_flight"`
	RequiredReserved int64                  `json:"required_reserved_in_flight"`
	MinimumSite      int64                  `json:"minimum_site_in_flight"`
	MinimumOrdinary  int64                  `json:"minimum_ordinary_in_flight"`
	MinimumReserved  int64                  `json:"minimum_reserved_in_flight"`
	FirstBelowTarget *time.Time             `json:"first_below_target_utc,omitempty"`
	OrdinaryFullRun  MixedSSERequestOutcome `json:"ordinary_full_run"`
	ReservedFullRun  MixedSSERequestOutcome `json:"reserved_full_run"`
	RequestErrorGate string                 `json:"full_run_request_error_gate"`
	BillingIntegrity string                 `json:"billing_integrity"`
	ProductionReady  string                 `json:"production_readiness"`
	Explanation      string                 `json:"explanation"`
}

// Counts include ramp and drain. Only stream overlap is measured in the
// designated steady window; full-run failure counts cannot attest to its SLO.
type MixedSSERequestOutcome struct {
	Attempted uint64 `json:"attempted"`
	Failed    uint64 `json:"failed"`
	HTTP429   uint64 `json:"http_429"`
	HTTP503   uint64 `json:"http_503"`
}

func mixedSSERequestOutcome(r Report) MixedSSERequestOutcome {
	return MixedSSERequestOutcome{Attempted: r.Summary.Attempted, Failed: r.Summary.Failed,
		HTTP429: r.Summary.HTTPStatuses["429"], HTTP503: r.Summary.HTTPStatuses["503"]}
}

func mixedSSERunHasErrors(r Report) bool {
	if r.Summary.Attempted == 0 || r.Summary.Failed > 0 || len(r.Summary.Errors) > 0 {
		return true
	}
	for code, count := range r.Summary.HTTPStatuses {
		if status, err := strconv.Atoi(code); count > 0 && (err != nil || status < 200 || status >= 300) {
			return true
		}
	}
	return false
}

func mixedSSECohort(r Report, start, end time.Time) error {
	if r.Evidence != "authenticated_gateway" || !r.Config.Stream || r.Interrupted || r.SSEOverlap == nil || r.SSEOverlap.Truncated {
		return errors.New("requires_complete_uninterrupted_authenticated_gateway_sse_evidence")
	}
	switch {
	case r.Config.Shards == 1 && r.Config.ShardIndex == 0 && len(r.MergedShards) == 0:
		// Single generator without a merge.
	case r.Config.Shards >= 1 && r.Config.ShardIndex == -1 && len(r.MergedShards) == r.Config.Shards:
		for i, index := range r.MergedShards {
			if index != i {
				return errors.New("requires_all_distinct_cohort_shards")
			}
		}
	default:
		return errors.New("requires_all_distinct_cohort_shards")
	}
	o := r.SSEOverlap
	// Use the intersection of complete per-generator seconds. StartedAt and
	// FinishedAt alone (especially on merged reports) are not that boundary.
	if start.Before(r.StartedAt.Add(r.Config.Ramp)) || start.Unix() < o.FirstEpochSecond ||
		end.Unix() > o.FirstEpochSecond+int64(len(o.Counts)) {
		return errors.New("window_requires_complete_seconds_after_each_cohort_ramp")
	}
	return nil
}

func checkMixedSSE(ordinary, reserved Report, start time.Time, seconds, siteMin, ordinaryMin, reservedMin int64) (MixedSSECheck, error) {
	if start.IsZero() || start.Nanosecond() != 0 || seconds <= 0 || seconds > maxSSEOverlapSeconds ||
		siteMin <= 0 || ordinaryMin <= 0 || reservedMin <= 0 || max(siteMin, ordinaryMin, reservedMin) > 1_000_000 {
		return MixedSSECheck{}, errors.New("invalid_mixed_sse_window_or_threshold")
	}
	start = start.UTC()
	end := start.Add(time.Duration(seconds) * time.Second)
	if ordinary.RunID == reserved.RunID || ordinary.Config.BaseURL == "" || ordinary.Config.BaseURL != reserved.Config.BaseURL ||
		strings.TrimSpace(ordinary.Config.EnvironmentLabel) == "" || ordinary.Config.EnvironmentLabel != reserved.Config.EnvironmentLabel {
		return MixedSSECheck{}, errors.New("requires_distinct_runs_for_the_same_labeled_target")
	}
	if err := mixedSSECohort(ordinary, start, end); err != nil {
		return MixedSSECheck{}, fmt.Errorf("ordinary cohort: %w", err)
	}
	if err := mixedSSECohort(reserved, start, end); err != nil {
		return MixedSSECheck{}, fmt.Errorf("reserved cohort: %w", err)
	}
	a, b := ordinary.SSEOverlap, reserved.SSEOverlap
	mixed := MixedSSECheck{Version: reportVersion, Status: "fail", OrdinaryRunID: ordinary.RunID, ReservedRunID: reserved.RunID,
		WindowStart: start, WindowEnd: end, ObservedSeconds: seconds, RequiredSite: siteMin, RequiredOrdinary: ordinaryMin, RequiredReserved: reservedMin,
		OrdinaryFullRun: mixedSSERequestOutcome(ordinary), ReservedFullRun: mixedSSERequestOutcome(reserved), RequestErrorGate: "not_checked",
		BillingIntegrity: "unknown_external_database_audit_required", ProductionReady: "unverified",
		Explanation: "client_semantic_sse_overlap_only_verify_disjoint_cohorts_accounting_and_target_infrastructure_separately",
	}
	ord := a.Counts[start.Unix()-a.FirstEpochSecond : end.Unix()-a.FirstEpochSecond]
	hot := b.Counts[start.Unix()-b.FirstEpochSecond : end.Unix()-b.FirstEpochSecond]
	mixed.MinimumOrdinary, mixed.MinimumReserved = slices.Min(ord), slices.Min(hot)
	mixed.MinimumSite = ord[0] + hot[0]
	for i, n := range ord {
		total := n + hot[i]
		mixed.MinimumSite = min(mixed.MinimumSite, total)
		if n >= ordinaryMin && hot[i] >= reservedMin && total >= siteMin {
			mixed.PassingSeconds++
		} else if mixed.FirstBelowTarget == nil {
			t := start.Add(time.Duration(i) * time.Second)
			mixed.FirstBelowTarget = &t
		}
	}
	if mixed.PassingSeconds == seconds {
		mixed.Status = "pass"
	}
	return mixed, nil
}

func checkMixedSSECommand(args []string) error {
	f := newFlags("check-mixed-sse")
	ordinaryPath := f.String("ordinary", "", "complete ordinary cohort report")
	reservedPath := f.String("reserved", "", "complete dedicated tenant cohort report")
	startAt := f.String("window-start", "", "explicit RFC3339 start with no fractional second")
	hold := f.Duration("hold", 0, "steady window duration in whole seconds")
	siteMin := f.Int64("site-min", 400000, "minimum same-second total")
	ordinaryMin := f.Int64("ordinary-min", 340000, "minimum ordinary cohort")
	reservedMin := f.Int64("reserved-min", 60000, "minimum reserved cohort")
	requireNoErrors := f.Bool("require-no-errors", false, "also require zero request errors over both complete runs, including ramp and drain")
	out := f.String("out", "-", "new JSON evidence record")
	if err := f.Parse(args); err != nil || f.NArg() != 0 || *ordinaryPath == "" || *reservedPath == "" || *hold <= 0 || *hold%time.Second != 0 {
		return errors.New("invalid_check_mixed_sse_arguments")
	}
	start, err := time.Parse(time.RFC3339, *startAt)
	if err != nil {
		return errors.New("window_start_requires_rfc3339")
	}
	ordinary, err := readReport(*ordinaryPath)
	if err != nil {
		return fmt.Errorf("ordinary cohort: %w", err)
	}
	reserved, err := readReport(*reservedPath)
	if err != nil {
		return fmt.Errorf("reserved cohort: %w", err)
	}
	for _, r := range []Report{ordinary, reserved} {
		if r.Config.Concurrency <= 0 || r.Config.Concurrency > 500000 || r.Config.Ramp < 0 {
			return errors.New("invalid_cohort_concurrency_or_ramp")
		}
	}
	result, err := checkMixedSSE(ordinary, reserved, start, int64(*hold/time.Second), *siteMin, *ordinaryMin, *reservedMin)
	if err != nil {
		return err
	}
	if *requireNoErrors {
		result.RequestErrorGate = "pass"
		if mixedSSERunHasErrors(ordinary) || mixedSSERunHasErrors(reserved) {
			result.RequestErrorGate = "fail"
		}
	}
	if err = writeJSON(*out, result); err != nil {
		return err
	}
	if result.Status != "pass" || result.RequestErrorGate == "fail" {
		return errAlreadyReported
	}
	return nil
}
