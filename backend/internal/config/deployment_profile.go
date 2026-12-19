package config

import (
	"encoding/hex"
	"fmt"
)

const (
	DeploymentProfileDefault = "default"
	DeploymentProfileCluster = "cluster"
)

// DeploymentConfig selects an operational contract, not a billing or run mode.
// It must never be inferred from the number of healthy replicas.
type DeploymentConfig struct {
	Profile string `mapstructure:"profile"`
}

func (d DeploymentConfig) IsCluster() bool { return d.Profile == DeploymentProfileCluster }

// DurableUsagePublisherLimits divides the existing local capture budget. The
// secondary publisher (legacy isolation or shared burst) never borrows from
// ordinary admission, including after an SSE handler stops waiting for capture.
func (c *Config) DurableUsagePublisherLimits() (ordinary, reserved int) {
	journal, admission := c.Billing.DurableUsageSettlement, c.Gateway.Admission
	if !journal.Enabled {
		return 0, 0
	}
	if c.Deployment.IsCluster() && admission.Enabled && admission.ReservedUserID > 0 {
		reserved = admission.InstanceReservedLimit
	} else if c.Deployment.IsCluster() && admission.Enabled {
		reserved = admission.InstanceBurstLimit
	}
	return journal.MaxInFlight - reserved, reserved
}

// DurableUsageBatchSizes bounds publication and settlement separately in auto
// mode. Consumers claim only already-ready jobs, so the larger bound does not
// add a coalescing delay at low traffic. Explicit caps keep their old meaning.
func (c *Config) DurableUsageBatchSizes() (publish, settle int) {
	if size := c.Billing.DurableUsageSettlement.BatchSize; size != 0 {
		return size, size
	}
	if c.Deployment.IsCluster() && c.Billing.InflightReservation.AdaptiveBatchEnabled {
		return 64, 128
	}
	return 64, 64
}

func (c *Config) validateDeploymentProfile() error {
	a, balance := c.Gateway.Admission, c.Billing.InflightReservation
	if (a.AdaptiveUserSlotBatchEnabled || a.InstanceBurstLimit > 0 || balance.AdaptiveBatchEnabled) && !c.Deployment.IsCluster() {
		return fmt.Errorf("adaptive batching and shared burst require cluster profile")
	}
	if balance.AdaptiveBatchEnabled && (a.ReservedUserID != 0 || balance.ReservedUserBatchEnabled) {
		return fmt.Errorf("adaptive balance batching requires gateway admission without a reserved tenant")
	}
	switch c.Deployment.Profile {
	case "", DeploymentProfileDefault:
		return nil
	case DeploymentProfileCluster:
	default:
		return fmt.Errorf("deployment.profile must be default or cluster")
	}
	admission, journal := c.Gateway.Admission, c.Billing.DurableUsageSettlement
	if c.RunMode != RunModeStandard || !admission.Enabled || !journal.Enabled || journal.DrainOnly {
		return fmt.Errorf("deployment.profile=cluster requires standard mode, gateway admission and durable settlement publishing")
	}
	// Journal validation already requires strict writer-backed holds and
	// fail-closed pricing. Its local limits must not silently cap eligible
	// text traffic below the site's per-instance admission slices.
	if journal.MaxInFlight < admission.InstanceRegularLimit+admission.InstanceReservedLimit ||
		journal.MaxInFlightPerUser < max(admission.RegularUserInstanceLimit, admission.InstanceReservedLimit, admission.BurstUserInstanceLimit) {
		return fmt.Errorf("cluster durable settlement in-flight limits must cover the gateway admission instance and per-user limits")
	}
	if _, reserved := c.DurableUsagePublisherLimits(); reserved > 0 && journal.PoolMaxOpenConns < journal.Workers+3 {
		return fmt.Errorf("cluster durable settlement pool must cover workers, health and both publishers (including the reserved settlement publisher)")
	}
	if c.Redis.PoolTimeoutMilliseconds <= 0 {
		return fmt.Errorf("deployment.profile=cluster requires a positive redis.pool_timeout_ms")
	}
	if !c.Ops.Metrics.Enabled {
		return fmt.Errorf("deployment.profile=cluster requires authenticated instance metrics")
	}
	if key, err := hex.DecodeString(c.Totp.EncryptionKey); !c.Totp.EncryptionKeyConfigured || err != nil || len(key) != 32 {
		return fmt.Errorf("deployment.profile=cluster requires a fixed TOTP_ENCRYPTION_KEY (64 hexadecimal characters)")
	}
	return nil
}
