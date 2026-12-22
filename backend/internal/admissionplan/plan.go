// Package admissionplan shares the offline budget model between Ops and the CLI.
// It never contacts a live system or applies a deployment configuration.
package admissionplan

import (
	"errors"
	"fmt"

	"github.com/Wei-Shaw/sub2api/internal/config"
)

var (
	ErrInvalidInput = errors.New("invalid targets, per-user threshold or resource bounds")
	ErrScale        = errors.New("cluster budget exceeds supported range")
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
}

// Plan for one hot user plus distinct ordinary users. Require a full extra
// grant for every rolling replica, but never count it in surviving capacity.
func (i Input) Plan() (Result, error) {
	p := Result{Assumption: "budget arithmetic only; balanced placement, one hot user, no throughput guarantee"}
	if i.Hot < 1 || i.Total <= i.Hot || i.Total > 2000000 || i.OrdinaryUser < 1 || i.OrdinaryUser >= i.Hot || i.Instance < 3 || i.Instance > 100000 || i.OrdinaryUser > i.Instance/2 ||
		i.Unavailable < 0 || i.Unavailable >= i.Replicas || i.Replicas > 100000 || i.Surge < 0 || i.Surge > 100000 || i.WriterPerReplica < 1 || i.WriterPerReplica > 100000 ||
		i.BodyMiB < 1 || i.BodyMiB > 2000000 || i.DispatchMax < 0 || i.DispatchMax > 100000 {
		return p, ErrInvalidInput
	}
	live := i.Replicas - i.Unavailable
	peak := i.Replicas + i.Surge
	if int64(i.Instance)*int64(peak) > 2000000 || int64(i.WriterPerReplica)*int64(peak) > 2000000000 {
		return p, ErrScale
	}
	p.RequiredSite = peak * i.Instance
	p.WriterConnections = peak * i.WriterPerReplica
	minHot := max(i.OrdinaryUser+1, (i.Hot+live-1)/live)
	minOrdinary := max(i.OrdinaryUser*2, (i.Total-i.Hot+live-1)/live)
	if minHot+minOrdinary > i.Instance {
		return p, ErrLanes
	}
	proportional := int(int64(i.Instance) * int64(i.Hot) / int64(i.Total))
	p.Burst = min(i.Instance-minOrdinary, max(minHot, proportional))
	p.Ordinary = i.Instance - p.Burst
	p.OrdinaryCapacity = live * p.Ordinary
	p.HotCapacity = live * min(p.Burst, i.Hot)
	p.MinimumJournal, p.MinimumUserJournal = i.Instance, p.Burst
	cfg := config.Config{Deployment: config.DeploymentConfig{Profile: config.DeploymentProfileCluster}}
	cfg.Gateway.RequestBodyMemoryBudgetBytes = int64(i.BodyMiB) << 20
	cfg.Billing.InflightReservation.AdaptiveBatchEnabled = true
	a := config.GatewayAdmissionConfig{Enabled: true, AdaptiveUserSlotBatchEnabled: true, SiteRegularLimit: i.Site, InstanceRegularLimit: i.Instance,
		RegularUserInstanceLimit: i.OrdinaryUser, InstanceBurstLimit: p.Burst, BurstUserInstanceLimit: p.Burst, DispatchMaxOutstanding: i.DispatchMax}
	cfg.Gateway.Admission = a
	_, burst, wallet := a.DispatchPartitions(cfg.DispatchCapacity())
	p.HotSimultaneousHandoffs = live * min(burst, wallet, p.Burst, i.Hot)
	var issues []error
	if i.Site < p.RequiredSite {
		issues = append(issues, fmt.Errorf("site budget %d < rolling requirement %d", i.Site, p.RequiredSite))
	}
	if i.WriterBudget < p.WriterConnections {
		issues = append(issues, fmt.Errorf("usable writer clients %d < rolling requirement %d", i.WriterBudget, p.WriterConnections))
	}
	return p, errors.Join(append(issues, a.Validate())...)
}
