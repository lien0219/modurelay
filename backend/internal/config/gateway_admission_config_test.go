package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLoadGatewayAdmissionPartitionConfig(t *testing.T) {
	resetViperWithJWTSecret(t)
	cfg, err := Load()
	require.NoError(t, err)
	require.False(t, cfg.Gateway.Admission.Enabled)
	for name, value := range map[string]string{
		"GATEWAY_ADMISSION_ENABLED": "true", "GATEWAY_ADMISSION_SITE_REGULAR_LIMIT": "370000",
		"GATEWAY_ADMISSION_SITE_RESERVED_LIMIT": "60000", "GATEWAY_ADMISSION_RESERVED_USER_ID": "42",
		"GATEWAY_ADMISSION_INSTANCE_REGULAR_LIMIT": "3700", "GATEWAY_ADMISSION_INSTANCE_RESERVED_LIMIT": "600",
		"GATEWAY_ADMISSION_REGULAR_USER_INSTANCE_LIMIT": "800",
	} {
		t.Setenv(name, value)
	}
	cfg, err = Load()
	require.NoError(t, err)
	require.Equal(t, 430000, cfg.Gateway.Admission.SiteRegularLimit+cfg.Gateway.Admission.SiteReservedLimit)
	require.EqualValues(t, 42, cfg.Gateway.Admission.ReservedUserID)
	t.Setenv("GATEWAY_ADMISSION_REGULAR_USER_INSTANCE_LIMIT", "3700")
	_, err = Load()
	require.ErrorContains(t, err, "must be at most half")
}

func TestDurableUsagePoolBudgetValidation(t *testing.T) {
	resetViperWithJWTSecret(t)
	t.Setenv("BILLING_DURABLE_USAGE_SETTLEMENT_DRAIN_ONLY", "true")
	t.Setenv("DATABASE_MAX_OPEN_CONNS", "24")
	t.Setenv("DATABASE_MAX_IDLE_CONNS", "24")
	t.Setenv("BILLING_DURABLE_USAGE_SETTLEMENT_POOL_MAX_OPEN_CONNS", "8")
	cfg, err := Load()
	require.NoError(t, err)
	require.Equal(t, 16, cfg.PrimaryBusinessMaxOpenConns())
	t.Setenv("BILLING_DURABLE_USAGE_SETTLEMENT_POOL_MAX_OPEN_CONNS", "3")
	_, err = Load()
	require.ErrorContains(t, err, "worker, pool")
	t.Setenv("BILLING_DURABLE_USAGE_SETTLEMENT_POOL_MAX_OPEN_CONNS", "13")
	_, err = Load()
	require.ErrorContains(t, err, "worker, pool")
}
