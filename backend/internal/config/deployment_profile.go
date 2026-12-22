package config

import (
	"encoding/hex"
	"fmt"
	"time"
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

// AdaptiveAdmissionWaits applies only to strict balance text traffic with both
// adaptive lanes enabled. Independent queue and transaction caps still apply.
type AdaptiveAdmissionWaits struct {
	Dispatch, UserSlot, Eligibility, Hold, Total time.Duration
}

func (c *Config) AdaptiveAdmissionWaits() AdaptiveAdmissionWaits {
	a, b := c.Gateway.Admission, c.Billing.InflightReservation
	wait := func(ms, fallback int) time.Duration {
		if ms == 0 {
			ms = fallback
		}
		return time.Duration(ms) * time.Millisecond
	}
	return AdaptiveAdmissionWaits{
		Dispatch:    wait(a.DispatchQueueWaitMS, 500),
		UserSlot:    wait(a.UserSlotQueueWaitMS, 300),
		Eligibility: wait(b.EligibilityQueueWaitMS, 500),
		Hold:        wait(b.HoldQueueWaitMS, 500),
		Total:       wait(b.AdmissionQueueBudgetMS, 1000),
	}
}

// ElasticDispatchEnabled requires both authoritative batch paths. With no
// ingress memory bound we keep the previous bounded handoff, never grow it.
func (c *Config) ElasticDispatchEnabled() bool {
	a := c.Gateway.Admission
	return c.Deployment.IsCluster() && a.Enabled && a.InstanceRegularLimit > 0 && a.DispatchPolicy != "fixed" &&
		a.AdaptiveUserSlotBatchEnabled && c.Billing.InflightReservation.AdaptiveBatchEnabled && c.Gateway.RequestBodyMemoryBudgetBytes > 0
}

// DispatchCapacity bounds active and waiting handoffs together. Charge a
// conservative 64 KiB planning unit independently of the actual byte limiter,
// which continues to account for buffered bodies throughout the request.
func (c *Config) DispatchCapacity() int {
	if !c.ElasticDispatchEnabled() {
		return 0
	}
	a := c.Gateway.Admission
	n := min(int64(a.InstanceRegularLimit), max(int64(1), c.Gateway.RequestBodyMemoryBudgetBytes/(64<<10)))
	if a.DispatchMaxOutstanding > 0 {
		n = min(n, int64(a.DispatchMaxOutstanding))
	}
	return int(n)
}

// DispatchPartitions mirrors the outer grant split without lending capacity
// across classes. The total cap is always checked as well (including n=1).
func (a GatewayAdmissionConfig) DispatchPartitions(n int) (ordinary, burst, wallet int) {
	if n <= 0 {
		return 0, 0, 0
	}
	if a.InstanceBurstLimit > 0 && a.InstanceRegularLimit > 0 {
		burst = max(1, int(int64(n)*int64(a.InstanceBurstLimit)/int64(a.InstanceRegularLimit)))
	}
	return max(1, n-burst), burst, max(1, 3*n/4)
}

func (c *Config) validateDeploymentProfile() error {
	a, balance := c.Gateway.Admission, c.Billing.InflightReservation
	for _, limit := range []struct {
		key        string
		value, max int
	}{
		{"gateway.admission.dispatch_queue_wait_ms", a.DispatchQueueWaitMS, 1000},
		{"gateway.admission.user_slot_queue_wait_ms", a.UserSlotQueueWaitMS, 1000},
		{"billing.inflight_reservation.eligibility_queue_wait_ms", balance.EligibilityQueueWaitMS, 1000},
		{"billing.inflight_reservation.hold_queue_wait_ms", balance.HoldQueueWaitMS, 1000},
		{"billing.inflight_reservation.admission_queue_budget_ms", balance.AdmissionQueueBudgetMS, 2000},
	} {
		if limit.value < 0 || limit.value > limit.max {
			return fmt.Errorf("%s must be between 0 and %d (0 = automatic)", limit.key, limit.max)
		}
	}
	if a.DispatchPolicy != "" && a.DispatchPolicy != "auto" && a.DispatchPolicy != "fixed" {
		return fmt.Errorf("gateway.admission.dispatch_policy must be auto or fixed")
	}
	if a.DispatchMaxOutstanding < 0 || a.DispatchMaxOutstanding > 100000 {
		return fmt.Errorf("gateway.admission.dispatch_max_outstanding must be in 0..100000")
	}
	if a.DispatchTargetMS != 0 && (a.DispatchTargetMS < 5 || a.DispatchTargetMS > 1000) {
		return fmt.Errorf("gateway.admission.dispatch_target_ms must be 0 or 5..1000")
	}
	if size := balance.AdmissionPoolMaxOpenConns; size != 0 {
		if !c.Deployment.IsCluster() || !balance.AdaptiveBatchEnabled || !a.AdaptiveUserSlotBatchEnabled ||
			size < 4 || size > 32 || size > c.PrimaryBusinessMaxOpenConns() {
			return fmt.Errorf("billing.inflight_reservation.admission_pool_max_open_conns requires both cluster batch lanes and 4..32 connections, at most half the post-settlement writer budget")
		}
	}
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
