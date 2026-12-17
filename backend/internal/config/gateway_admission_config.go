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
}

func (a GatewayAdmissionConfig) Validate() error {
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
	if a.RegularUserInstanceLimit < 1 || a.RegularUserInstanceLimit > a.InstanceRegularLimit/2 {
		return fmt.Errorf("gateway.admission regular_user_instance_limit must be at most half the instance regular capacity")
	}
	if a.ReservedUserID < 0 || (a.ReservedUserID > 0) != (a.SiteReservedLimit > 0) || (a.ReservedUserID > 0) != (a.InstanceReservedLimit > 0) {
		return fmt.Errorf("gateway.admission reserved_user_id and both reserved limits must be set together")
	}
	return nil
}
