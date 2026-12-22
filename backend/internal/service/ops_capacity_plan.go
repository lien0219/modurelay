package service

import (
	"context"
	"time"
)

// Explicit allowlist: no DSN, token, host, account, or other server settings.
// A reporting replica count is not a configured replica count. Do not guess
// the writer budget from max_connections (reserves and other clients vary).
type OpsCapacityPlanContext struct {
	Cluster          bool             `json:"cluster"`
	Elastic          bool             `json:"elastic"`
	Replicas         *int             `json:"replicas"`
	Site             int              `json:"site"`
	Instance         int              `json:"instance"`
	OrdinaryUser     int              `json:"ordinary_user"`
	Burst            int              `json:"burst"`
	BurstUser        int              `json:"burst_user"`
	Journal          int              `json:"journal"`
	UserJournal      int              `json:"user_journal"`
	BodyMiB          int64            `json:"body_mib"`
	DispatchMax      int              `json:"dispatch_max"`
	DispatchWaitMS   int              `json:"dispatch_wait_ms"`
	QueueBudgetMS    int              `json:"queue_budget_ms"`
	AdmissionPool    int              `json:"admission_pool"`
	DispatchWindow   *int             `json:"dispatch_window"`
	DispatchCeiling  *int             `json:"dispatch_ceiling"`
	DispatchTimeouts *uint64          `json:"dispatch_timeouts"`
	WriterPerReplica *int             `json:"writer_per_replica"`
	PostgreSQL       *planConnections `json:"postgresql"`
	Redis            *planConnections `json:"redis"`
	SampleAt         *time.Time       `json:"sample_at"`
}

type planConnections struct {
	Used  int64 `json:"used"`
	Limit int64 `json:"limit"`
}

func planSample(c OpsDatabaseInstanceCapacity) *planConnections {
	if c.State != "Available" || c.Used == nil || c.Limit == nil || *c.Used < 0 || *c.Limit <= 0 {
		return nil
	}
	return &planConnections{Used: *c.Used, Limit: *c.Limit}
}

func (s *OpsService) CapacityPlanContext(ctx context.Context) OpsCapacityPlanContext {
	var out OpsCapacityPlanContext
	if cfg := s.cfg; cfg != nil {
		a := cfg.Gateway.Admission
		out.Cluster = cfg.Deployment.IsCluster()
		out.Elastic = cfg.ElasticDispatchEnabled()
		out.Site, out.Instance, out.OrdinaryUser = a.SiteRegularLimit, a.InstanceRegularLimit, a.RegularUserInstanceLimit
		out.Burst, out.BurstUser = a.InstanceBurstLimit, a.BurstUserInstanceLimit
		out.Journal, out.UserJournal = cfg.Billing.DurableUsageSettlement.MaxInFlight, cfg.Billing.DurableUsageSettlement.MaxInFlightPerUser
		out.BodyMiB = cfg.Gateway.RequestBodyMemoryBudgetBytes >> 20
		out.DispatchMax = a.DispatchMaxOutstanding
		waits := cfg.AdaptiveAdmissionWaits()
		out.DispatchWaitMS = int(waits.Dispatch.Milliseconds())
		out.QueueBudgetMS = int(waits.Total.Milliseconds())
		out.AdmissionPool = cfg.Billing.InflightReservation.AdmissionPoolMaxOpenConns
		// The controller is process-local. Never scale a live window or a
		// cumulative timeout counter by the observed replica count.
		if ceiling := int(dispatchMetrics.ceiling.Load()); out.Elastic && ceiling > 0 {
			window := int(dispatchMetrics.window.Load())
			timeouts := userSlotBatchCounters.dispatchQueueTimeout.Load()
			out.DispatchWindow, out.DispatchCeiling, out.DispatchTimeouts = &window, &ceiling, &timeouts
		}
		// Only local, bounded writer pools. Do not multiply or sum the
		// cluster's reported pools as if they belonged to this process.
		out.WriterPerReplica = planWriterLimit(s.InstanceDatabasePools(), cfg.Billing.DurableUsageSettlement.PoolEnabled(), cfg.Billing.InflightReservation.AdmissionPoolMaxOpenConns > 0)
	}
	// Reuse the existing heartbeat and cached infrastructure snapshots, never
	// issue a live capacity probe per keystroke or when calculating a plan.
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if snap, err := s.AlertClusterRuntimeSnapshot(ctx); err == nil && snap != nil && snap.Scope == "cluster" && snap.InstanceCount > 0 && recentPlanSample(snap.CreatedAt, opsRuntimeTTL) {
		out.Replicas = &snap.InstanceCount
	}
	if s.opsRepo != nil {
		snap, err := s.opsRepo.GetLatestSystemMetrics(ctx, 1)
		if err == nil && snap != nil && snap.Capacity != nil && recentPlanSample(snap.CreatedAt, 3*time.Minute) {
			out.PostgreSQL = planSample(snap.Capacity.PostgreSQL)
			out.Redis = planSample(snap.Capacity.Redis)
			if out.PostgreSQL != nil || out.Redis != nil {
				out.SampleAt = &snap.CreatedAt
			}
		}
	}
	return out
}

func recentPlanSample(at time.Time, ttl time.Duration) bool {
	age := time.Since(at)
	return age >= 0 && age < ttl
}

func planWriterLimit(pools []OpsDatabasePoolStats, journal, admission bool) *int {
	need := map[string]bool{"primary": true, "advisory_lock": true, "billing_background": true}
	if journal {
		need["billing_settlement"] = true
	}
	if admission {
		need["billing_admission"] = true
	}
	total := 0
	for _, p := range pools {
		if p.Role == "read_replica" {
			continue
		}
		if !need[p.Role] || p.Limit <= 0 {
			return nil
		}
		total += p.Limit
		delete(need, p.Role)
	}
	if len(need) != 0 {
		return nil
	}
	return &total
}
