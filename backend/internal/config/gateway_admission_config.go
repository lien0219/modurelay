package config

import "fmt"

// GatewayAdmissionConfig partitions one measured gateway budget into regular
// traffic and an explicitly authorized large tenant. All replicas on one
// writer must use the same site limits and reserved user ID. The enable bit
// requires a drained rollout; old or disabled processes don't count grants.
type GatewayAdmissionConfig struct {
	Enabled                  bool  `mapstructure:"enabled"`
	SiteRegularLimit         int   `mapstructure:"site_regular_limit"`
	SiteReservedLimit        int   `mapstructure:"site_reserved_limit"`
	ReservedUserID           int64 `mapstructure:"reserved_user_id"`
	InstanceRegularLimit     int   `mapstructure:"instance_regular_limit"`
	InstanceReservedLimit    int   `mapstructure:"instance_reserved_limit"`
	RegularUserInstanceLimit int   `mapstructure:"regular_user_instance_limit"`
	// Group Redis operations for the reserved tenant only. No local permits.
	ReservedUserSlotBatchEnabled bool `mapstructure:"reserved_user_slot_batch_enabled"`
	AdaptiveUserSlotBatchEnabled bool `mapstructure:"adaptive_user_slot_batch_enabled"`
	// Queue time only. Zero selects the built-in adaptive text budget.
	DispatchQueueWaitMS int `mapstructure:"dispatch_queue_wait_ms"`
	UserSlotQueueWaitMS int `mapstructure:"user_slot_queue_wait_ms"`
	// Elastic handoff pacing is local; it never grants a Redis slot or a site lease.
	DispatchPolicy         string `mapstructure:"dispatch_policy"`
	DispatchMaxOutstanding int    `mapstructure:"dispatch_max_outstanding"`
	DispatchTargetMS       int    `mapstructure:"dispatch_target_ms"`
	// Burst capacity is carved out of the existing regular grant. Placement
	// uses the server-derived user concurrency entitlement, not observed load.
	InstanceBurstLimit     int `mapstructure:"instance_burst_limit"`
	BurstUserInstanceLimit int `mapstructure:"burst_user_instance_limit"`
}

func (a GatewayAdmissionConfig) UsesBurstLane(userConcurrency int) bool {
	return a.InstanceBurstLimit > 0 && userConcurrency > a.RegularUserInstanceLimit
}

func (a GatewayAdmissionConfig) Validate() error {
	if (a.InstanceBurstLimit != 0 || a.BurstUserInstanceLimit != 0 || a.AdaptiveUserSlotBatchEnabled) && (!a.Enabled || a.ReservedUserID != 0) {
		return fmt.Errorf("shared burst and adaptive slot batching require gateway admission without a reserved tenant")
	}
	if a.ReservedUserSlotBatchEnabled && (!a.Enabled || a.ReservedUserID <= 0) {
		return fmt.Errorf("gateway.admission.reserved_user_slot_batch_enabled requires an enabled reserved tenant")
	}
	if !a.Enabled {
		return nil
	}
	const siteLimitBound = 2_000_000 // a configuration/overflow bound, not measured capacity
	if a.SiteRegularLimit < 2 || a.SiteRegularLimit > siteLimitBound ||
		a.SiteReservedLimit < 0 || a.SiteReservedLimit > siteLimitBound-a.SiteRegularLimit ||
		a.InstanceRegularLimit < 2 || a.InstanceRegularLimit > a.SiteRegularLimit ||
		a.InstanceReservedLimit < 0 || a.InstanceReservedLimit > a.SiteReservedLimit {
		return fmt.Errorf("gateway.admission site and instance limits are invalid")
	}
	if a.InstanceBurstLimit < 0 || a.InstanceBurstLimit > a.InstanceRegularLimit-2 ||
		(a.InstanceBurstLimit == 0 && a.BurstUserInstanceLimit != 0) ||
		(a.InstanceBurstLimit > 0 && (a.BurstUserInstanceLimit <= a.RegularUserInstanceLimit || a.BurstUserInstanceLimit > a.InstanceBurstLimit)) {
		return fmt.Errorf("gateway.admission burst limits must leave ordinary capacity and bound each burst user")
	}
	if a.RegularUserInstanceLimit < 1 || a.RegularUserInstanceLimit > (a.InstanceRegularLimit-a.InstanceBurstLimit)/2 {
		return fmt.Errorf("gateway.admission regular_user_instance_limit must be at most half the instance regular capacity")
	}
	if a.ReservedUserID < 0 || (a.ReservedUserID > 0) != (a.SiteReservedLimit > 0) || (a.ReservedUserID > 0) != (a.InstanceReservedLimit > 0) {
		return fmt.Errorf("gateway.admission reserved_user_id and both reserved limits must be set together")
	}
	return nil
}
