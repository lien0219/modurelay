// Package admissionplan shares the offline budget model between Ops and the CLI.
// It never contacts a live system or applies a deployment configuration.
package admissionplan

import (
	"errors"
	"fmt"
	"sort"

	"github.com/Wei-Shaw/sub2api/internal/config"
)

var (
	ErrInvalidInput = errors.New("invalid targets, per-user threshold or resource bounds")
	ErrScale        = errors.New("cluster budget exceeds supported range")
	ErrTested       = errors.New("target exceeds the supplied per-replica load-test reference after headroom")
	ErrQuota        = errors.New("global hot user quota must exceed the ordinary threshold and cover the hot target")
	ErrLanes        = errors.New("cannot cover both lanes after loss; check instance count and ordinary user threshold")
)

type Input struct {
	Total            int `json:"total"`
	Hot              int `json:"hot"`
	Replicas         int `json:"replicas"`
	Unavailable      int `json:"loss"`
	Surge            int `json:"surge"`
	Instance         int `json:"instance"`
	OrdinaryUser     int `json:"ordinary_user"`
	Site             int `json:"site"`
	WriterBudget     int `json:"writer_budget"`
	WriterPerReplica int `json:"writer_per_replica"`
	BodyMiB          int `json:"body_mib"`
	DispatchMax      int `json:"dispatch_max"`
	// Both burst limits zero request automatic partitioning. A zero global
	// entitlement is unknown, not an approval for any particular user.
	Burst            int `json:"burst"`
	BurstUser        int `json:"burst_user"`
	HotQuota         int `json:"hot_quota"`
	HeadroomPct      int `json:"headroom_pct"`
	TestedPerReplica int `json:"tested_per_replica"`
	DispatchWaitMS   int `json:"dispatch_wait_ms"`
	QueueBudgetMS    int `json:"queue_budget_ms"`
}

type Result struct {
	Assumption              string `json:"assumption"`
	RequiredSite            int    `json:"site_grant_required_including_surge"`
	WriterConnections       int    `json:"writer_client_ceiling_including_surge"`
	Ordinary                int    `json:"ordinary_slots_per_replica"`
	Burst                   int    `json:"burst_slots_per_replica"`
	OrdinaryCapacity        int    `json:"ordinary_slots_after_loss"`
	HotCapacity             int    `json:"single_hot_user_slots_after_loss"`
	HotSimultaneousHandoffs int    `json:"single_hot_user_handoff_ceiling_after_loss"`
	MinimumJournal          int    `json:"minimum_journal_max_in_flight_per_replica"`
	MinimumUserJournal      int    `json:"minimum_journal_max_in_flight_per_user"`
	BurstUser               int    `json:"burst_user_slots_per_replica"`
	RequiredTotal           int    `json:"required_total_per_replica"`
	RequiredOrdinary        int    `json:"required_ordinary_per_replica"`
	RequiredHot             int    `json:"required_hot_per_replica"`
	MinimumReplicas         int    `json:"minimum_replicas"`
	MaximumReplicas         int    `json:"maximum_replicas"`
	DispatchWaitMS          int    `json:"dispatch_wait_ms"`
	QueueBudgetMS           int    `json:"queue_budget_ms"`
}

// Each surviving replica must fit its share *after* rounding usable slots
// down. Spare slots cannot be borrowed across replicas or between lanes.
func (i Input) required(n, live int) int {
	share := (n + live - 1) / live
	keep := 100 - i.HeadroomPct
	return (share*100 + keep - 1) / keep
}

func (i Input) fits(live int) bool {
	ordinary, hot := i.required(i.Total-i.Hot, live), i.required(i.Hot, live)
	if i.Burst != 0 {
		return ordinary <= i.Instance-i.Burst && hot <= i.BurstUser
	}
	if hot > 0 {
		hot = max(hot, i.OrdinaryUser+1)
	}
	return max(ordinary, i.OrdinaryUser*2)+hot <= i.Instance
}

// Never count rolling replicas as survivors. The lower bound assumes the
// user entitlement can be granted; it is checked independently of replica count.
func (i Input) replicaBounds() (minimum, maximum int) {
	limit := min(100000, min(2000000/i.Instance, 2000000000/i.WriterPerReplica)-i.Surge)
	maximum = max(0, min(limit, i.Site/i.Instance-i.Surge, i.WriterBudget/i.WriterPerReplica-i.Surge))
	if limit <= i.Unavailable {
		return 0, maximum
	}
	survivors := limit - i.Unavailable
	n := sort.Search(survivors, func(k int) bool {
		return i.fits(k+1) && (i.TestedPerReplica == 0 || i.required(i.Total, k+1) <= i.TestedPerReplica)
	})
	if n == survivors {
		return 0, maximum
	}
	return n + 1 + i.Unavailable, maximum
}

func (i Input) validBounds() bool {
	between := func(n, low, high int) bool { return n >= low && n <= high }
	return between(i.Total, 1, 2_000_000) && between(i.Hot, 0, i.Total) && between(i.HotQuota, 0, 2_000_000) &&
		(i.Hot == 0 || i.HotQuota > 0 || i.Hot > i.OrdinaryUser) &&
		between(i.Instance, 3, 100_000) && between(i.OrdinaryUser, 1, i.Instance/2) &&
		between(i.HeadroomPct, 0, 90) && between(i.TestedPerReplica, 0, 100_000) &&
		between(i.Replicas, 1, 100_000) && between(i.Unavailable, 0, i.Replicas-1) && between(i.Surge, 0, 100_000) &&
		between(i.WriterPerReplica, 1, 100_000) && between(i.WriterBudget, 1, 2_000_000_000) &&
		between(i.Site, 2, 2_000_000) && between(i.BodyMiB, 1, 2_000_000) && between(i.DispatchMax, 0, 100_000) &&
		between(i.DispatchWaitMS, 0, 1000) && between(i.QueueBudgetMS, 0, 2000)
}

// Plan models a homogeneous cluster under balanced placement. Surge replicas
// consume complete grants and writer budgets, never serving capacity.
func (i Input) Plan() (Result, error) {
	p := Result{Assumption: "budget arithmetic only; balanced placement, at most one hot user, no throughput guarantee"}
	if !i.validBounds() {
		return p, ErrInvalidInput
	}
	// Validate manual allocations against the same invariants as the gateway.
	// The actual site budget may be too small: report that as a deficit below.
	a := config.GatewayAdmissionConfig{Enabled: true, AdaptiveUserSlotBatchEnabled: true, SiteRegularLimit: i.Instance,
		InstanceRegularLimit: i.Instance, RegularUserInstanceLimit: i.OrdinaryUser, InstanceBurstLimit: i.Burst,
		BurstUserInstanceLimit: i.BurstUser, DispatchMaxOutstanding: i.DispatchMax, DispatchQueueWaitMS: i.DispatchWaitMS}
	if a.Validate() != nil {
		return p, ErrInvalidInput
	}
	cfg := config.Config{Deployment: config.DeploymentConfig{Profile: config.DeploymentProfileCluster}}
	cfg.Gateway.RequestBodyMemoryBudgetBytes = int64(i.BodyMiB) << 20
	cfg.Billing.InflightReservation.AdaptiveBatchEnabled = true
	cfg.Billing.InflightReservation.AdmissionQueueBudgetMS = i.QueueBudgetMS
	cfg.Gateway.Admission = a
	waits := cfg.AdaptiveAdmissionWaits()
	p.DispatchWaitMS, p.QueueBudgetMS = int(waits.Dispatch.Milliseconds()), int(waits.Total.Milliseconds())
	live, peak := i.Replicas-i.Unavailable, i.Replicas+i.Surge
	p.RequiredOrdinary, p.RequiredHot = i.required(i.Total-i.Hot, live), i.required(i.Hot, live)
	p.RequiredTotal = i.required(i.Total, live)
	p.MinimumReplicas, p.MaximumReplicas = i.replicaBounds()
	if int64(i.Instance)*int64(peak) > 2000000 || int64(i.WriterPerReplica)*int64(peak) > 2000000000 {
		return p, ErrScale
	}
	p.RequiredSite, p.WriterConnections = peak*i.Instance, peak*i.WriterPerReplica
	var issues []error
	if i.Site < p.RequiredSite {
		issues = append(issues, fmt.Errorf("site budget %d < rolling requirement %d", i.Site, p.RequiredSite))
	}
	if i.WriterBudget < p.WriterConnections {
		issues = append(issues, fmt.Errorf("usable writer clients %d < rolling requirement %d", i.WriterBudget, p.WriterConnections))
	}
	if i.Hot > 0 && i.HotQuota > 0 && (i.HotQuota < i.Hot || i.HotQuota <= i.OrdinaryUser) {
		issues = append(issues, ErrQuota)
	}
	if i.TestedPerReplica > 0 && p.RequiredTotal > i.TestedPerReplica {
		issues = append(issues, ErrTested)
	}
	if !i.fits(live) {
		return p, errors.Join(append(issues, ErrLanes)...)
	}
	if i.Burst == 0 && i.Hot > 0 {
		minHot := max(i.OrdinaryUser+1, p.RequiredHot)
		minOrdinary := max(i.OrdinaryUser*2, p.RequiredOrdinary)
		proportional := int(int64(i.Instance) * int64(i.Hot) / int64(i.Total))
		a.InstanceBurstLimit = min(i.Instance-minOrdinary, max(minHot, proportional))
		a.BurstUserInstanceLimit = a.InstanceBurstLimit
	}
	if err := a.Validate(); err != nil {
		return p, err
	}
	cfg.Gateway.Admission = a
	p.Burst, p.Ordinary = a.InstanceBurstLimit, i.Instance-a.InstanceBurstLimit
	p.BurstUser = a.BurstUserInstanceLimit
	p.MinimumJournal, p.MinimumUserJournal = i.Instance, max(a.BurstUserInstanceLimit, i.OrdinaryUser)
	usable := func(slots int) int { return slots * (100 - i.HeadroomPct) / 100 * live }
	p.OrdinaryCapacity = usable(p.Ordinary)
	p.HotCapacity = usable(a.BurstUserInstanceLimit)
	_, burst, wallet := a.DispatchPartitions(cfg.DispatchCapacity())
	p.HotSimultaneousHandoffs = min(live*min(burst, wallet, a.BurstUserInstanceLimit), p.HotCapacity)
	// One user's server entitlement is global, not a new grant on every pod.
	if i.HotQuota > 0 {
		if !a.UsesBurstLane(i.HotQuota) {
			p.HotCapacity = 0
		}
		p.HotCapacity = min(p.HotCapacity, i.HotQuota)
		p.HotSimultaneousHandoffs = min(p.HotSimultaneousHandoffs, p.HotCapacity)
	}
	return p, errors.Join(issues...)
}
