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

// DurableUsagePublisherLimits divides the existing local capture budget. A
// reserved lane never borrows from ordinary admission, even after an SSE handler
// has stopped waiting but its journal write is still outstanding.
func (c *Config) DurableUsagePublisherLimits() (ordinary, reserved int) {
	journal, admission := c.Billing.DurableUsageSettlement, c.Gateway.Admission
	if !journal.Enabled {
		return 0, 0
	}
	if c.Deployment.IsCluster() && admission.Enabled && admission.ReservedUserID > 0 {
		reserved = admission.InstanceReservedLimit
	}
	return journal.MaxInFlight - reserved, reserved
}

func (c *Config) validateDeploymentProfile() error {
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
		journal.MaxInFlightPerUser < max(admission.RegularUserInstanceLimit, admission.InstanceReservedLimit) {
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
