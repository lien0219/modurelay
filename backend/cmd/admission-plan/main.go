// Command admission-plan checks homogeneous cluster budgets offline. It
// deliberately neither loads application secrets nor writes deployment config.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/Wei-Shaw/sub2api/internal/config"
)

type AdmissionPlanInput struct {
	Total, Hot, Replicas, Unavailable, Surge, Instance, OrdinaryUser, Site int
	WriterBudget, WriterPerReplica, BodyMiB, DispatchMax                   int
}

type capacityPlan struct {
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
func (i AdmissionPlanInput) Plan() (capacityPlan, error) {
	p := capacityPlan{Assumption: "budget arithmetic only; balanced placement, one hot user, no throughput guarantee"}
	if i.Hot < 1 || i.Total <= i.Hot || i.Total > 2000000 || i.OrdinaryUser < 1 || i.OrdinaryUser >= i.Hot || i.Instance < 3 || i.Instance > 100000 || i.OrdinaryUser > i.Instance/2 ||
		i.Unavailable < 0 || i.Unavailable >= i.Replicas || i.Replicas > 100000 || i.Surge < 0 || i.Surge > 100000 || i.WriterPerReplica < 1 || i.WriterPerReplica > 100000 ||
		i.BodyMiB < 1 || i.BodyMiB > 2000000 || i.DispatchMax < 0 || i.DispatchMax > 100000 {
		return p, errors.New("invalid targets, per-user threshold or resource bounds")
	}
	live := i.Replicas - i.Unavailable
	peak := i.Replicas + i.Surge
	if int64(i.Instance)*int64(peak) > 2000000 || int64(i.WriterPerReplica)*int64(peak) > 2000000000 {
		return p, errors.New("cluster budget exceeds supported range")
	}
	p.RequiredSite = peak * i.Instance
	p.WriterConnections = peak * i.WriterPerReplica
	minHot := max(i.OrdinaryUser+1, (i.Hot+live-1)/live)
	minOrdinary := max(i.OrdinaryUser*2, (i.Total-i.Hot+live-1)/live)
	if minHot+minOrdinary > i.Instance {
		return p, errors.New("cannot cover both lanes after loss; check instance count and ordinary user threshold")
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

func main() {
	var i AdmissionPlanInput
	flag.IntVar(&i.Total, "total", 400000, "combined in-flight target")
	flag.IntVar(&i.Hot, "hot", 60000, "single hot user target included in total")
	flag.IntVar(&i.Replicas, "replicas", 0, "steady replica count")
	flag.IntVar(&i.Unavailable, "loss", 1, "replicas unavailable under failure")
	flag.IntVar(&i.Surge, "surge", 1, "additional grants during rollout")
	flag.IntVar(&i.Instance, "instance", 0, "validated total slots per instance")
	flag.IntVar(&i.OrdinaryUser, "ordinary-user", 0, "ordinary per-user ceiling and burst classification threshold")
	flag.IntVar(&i.Site, "site", 0, "site regular grant budget")
	flag.IntVar(&i.WriterBudget, "writer-budget", 0, "usable writer connections after reserves and other clients")
	flag.IntVar(&i.WriterPerReplica, "writer-per-replica", 0, "writer connections including advisory and background pools")
	flag.IntVar(&i.BodyMiB, "body-mib", 0, "request body memory budget per instance in MiB")
	flag.IntVar(&i.DispatchMax, "dispatch-max", 0, "optional dispatch_max_outstanding")
	flag.Parse()
	p, err := i.Plan()
	if flag.NArg() != 0 {
		err = errors.New("unexpected positional arguments")
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if outErr := enc.Encode(p); outErr != nil {
		err = errors.Join(err, outErr)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
