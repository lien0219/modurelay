package config

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestClusterDeploymentProfileRejectsDrift(t *testing.T) {
	resetViperWithJWTSecret(t)
	for name, value := range map[string]string{
		"DEPLOYMENT_PROFILE":                                                      "cluster",
		"GATEWAY_ADMISSION_ENABLED":                                               "true",
		"GATEWAY_ADMISSION_SITE_REGULAR_LIMIT":                                    "2560",
		"GATEWAY_ADMISSION_SITE_RESERVED_LIMIT":                                   "640",
		"GATEWAY_ADMISSION_RESERVED_USER_ID":                                      "42",
		"GATEWAY_ADMISSION_INSTANCE_REGULAR_LIMIT":                                "512",
		"GATEWAY_ADMISSION_INSTANCE_RESERVED_LIMIT":                               "128",
		"GATEWAY_ADMISSION_REGULAR_USER_INSTANCE_LIMIT":                           "64",
		"BILLING_INFLIGHT_RESERVATION_ENABLED":                                    "true",
		"BILLING_INFLIGHT_RESERVATION_ENFORCE_BALANCE_LIMIT_ON_FIRST_RESERVATION": "true",
		"BILLING_INFLIGHT_RESERVATION_FAIL_CLOSED_ON_UNPRICED":                    "true",
		"BILLING_DURABLE_USAGE_SETTLEMENT_ENABLED":                                "true",
		"BILLING_DURABLE_USAGE_SETTLEMENT_MAX_IN_FLIGHT":                          "640",
		"BILLING_DURABLE_USAGE_SETTLEMENT_MAX_IN_FLIGHT_PER_USER":                 "128",
		"TOTP_ENCRYPTION_KEY":                                                     strings.Repeat("01", 32),
		"OPS_METRICS_ENABLED":                                                     "true",
		"OPS_METRICS_TOKEN":                                                       "test-metrics-token",
		"REDIS_POOL_TIMEOUT_MS":                                                   "250",
	} {
		t.Setenv(name, value)
	}
	cfg, err := LoadForBootstrap()
	require.NoError(t, err)
	require.True(t, cfg.Deployment.IsCluster())
	require.False(t, cfg.Billing.InflightReservation.ReservedUserBatchEnabled)
	require.False(t, cfg.Gateway.Admission.ReservedUserSlotBatchEnabled)
	ordinary, reserved := cfg.DurableUsagePublisherLimits()
	require.Equal(t, 512, ordinary)
	require.Equal(t, 128, reserved)
	t.Run("without a reserved tenant the original pool floor still works", func(t *testing.T) {
		t.Setenv("GATEWAY_ADMISSION_RESERVED_USER_ID", "0")
		t.Setenv("GATEWAY_ADMISSION_SITE_RESERVED_LIMIT", "0")
		t.Setenv("GATEWAY_ADMISSION_INSTANCE_RESERVED_LIMIT", "0")
		t.Setenv("BILLING_DURABLE_USAGE_SETTLEMENT_POOL_MAX_OPEN_CONNS", "4")
		cfg, err := LoadForBootstrap()
		require.NoError(t, err)
		ordinary, reserved := cfg.DurableUsagePublisherLimits()
		require.Equal(t, 640, ordinary)
		require.Zero(t, reserved)
	})
	t.Run("authorized reserved user slot batches", func(t *testing.T) {
		t.Setenv("GATEWAY_ADMISSION_RESERVED_USER_SLOT_BATCH_ENABLED", "true")
		cfg, err := LoadForBootstrap()
		require.NoError(t, err)
		require.True(t, cfg.Gateway.Admission.ReservedUserSlotBatchEnabled)
		t.Setenv("DEPLOYMENT_PROFILE", "default")
		_, err = LoadForBootstrap()
		require.ErrorContains(t, err, "reserved_user_slot_batch_enabled requires cluster profile")
		t.Setenv("DEPLOYMENT_PROFILE", "cluster")
		t.Setenv("GATEWAY_ADMISSION_ENABLED", "false")
		_, err = LoadForBootstrap()
		require.ErrorContains(t, err, "reserved_user_slot_batch_enabled requires an enabled reserved tenant")
	})
	t.Run("authorized reserved balance lane", func(t *testing.T) {
		t.Setenv("BILLING_INFLIGHT_RESERVATION_RESERVED_USER_BATCH_ENABLED", "true")
		cfg, err := LoadForBootstrap()
		require.NoError(t, err)
		require.True(t, cfg.Billing.InflightReservation.ReservedUserBatchEnabled)
		t.Setenv("DEPLOYMENT_PROFILE", "default")
		_, err = LoadForBootstrap()
		require.ErrorContains(t, err, "reserved_user_batch_enabled requires cluster profile")
		t.Setenv("DEPLOYMENT_PROFILE", "cluster")
		t.Setenv("GATEWAY_ADMISSION_SITE_RESERVED_LIMIT", "0")
		t.Setenv("GATEWAY_ADMISSION_INSTANCE_RESERVED_LIMIT", "0")
		t.Setenv("GATEWAY_ADMISSION_RESERVED_USER_ID", "0")
		_, err = LoadForBootstrap()
		require.ErrorContains(t, err, "reserved_user_batch_enabled requires cluster profile and a reserved gateway tenant")
	})
	t.Run("shared burst has its own publisher budget without a user ID", func(t *testing.T) {
		for key, value := range map[string]string{
			"GATEWAY_ADMISSION_RESERVED_USER_ID": "0", "GATEWAY_ADMISSION_SITE_RESERVED_LIMIT": "0", "GATEWAY_ADMISSION_INSTANCE_RESERVED_LIMIT": "0",
			"GATEWAY_ADMISSION_INSTANCE_BURST_LIMIT": "320", "GATEWAY_ADMISSION_BURST_USER_INSTANCE_LIMIT": "192",
			"GATEWAY_ADMISSION_ADAPTIVE_USER_SLOT_BATCH_ENABLED": "true", "BILLING_INFLIGHT_RESERVATION_ADAPTIVE_BATCH_ENABLED": "true",
			"BILLING_DURABLE_USAGE_SETTLEMENT_MAX_IN_FLIGHT_PER_USER": "192",
		} {
			t.Setenv(key, value)
		}
		cfg, err := LoadForBootstrap()
		require.NoError(t, err)
		require.True(t, cfg.Gateway.Admission.AdaptiveUserSlotBatchEnabled)
		require.True(t, cfg.Billing.InflightReservation.AdaptiveBatchEnabled)
		ordinary, burst := cfg.DurableUsagePublisherLimits()
		require.Equal(t, 320, ordinary)
		require.Equal(t, 320, burst)
		t.Run("bounded elastic admission", func(t *testing.T) {
			for k, v := range map[string]string{
				"DATABASE_MAX_OPEN_CONNS": "64", "DATABASE_MAX_IDLE_CONNS": "48",
				"GATEWAY_ADMISSION_DISPATCH_POLICY": "auto", "GATEWAY_ADMISSION_DISPATCH_MAX_OUTSTANDING": "480",
				"GATEWAY_ADMISSION_DISPATCH_TARGET_MS": "125", "BILLING_INFLIGHT_RESERVATION_ADMISSION_POOL_MAX_OPEN_CONNS": "8",
			} {
				t.Setenv(k, v)
			}
			parsed, err := LoadForBootstrap()
			require.NoError(t, err)
			require.Equal(t, 48, parsed.PrimaryBusinessMaxOpenConns())
			for k, v := range map[string]string{
				"GATEWAY_ADMISSION_DISPATCH_POLICY": "unbounded", "GATEWAY_ADMISSION_DISPATCH_MAX_OUTSTANDING": "-1",
				"GATEWAY_ADMISSION_DISPATCH_TARGET_MS": "9999", "BILLING_INFLIGHT_RESERVATION_ADMISSION_POOL_MAX_OPEN_CONNS": "32",
				"BILLING_INFLIGHT_RESERVATION_ADAPTIVE_BATCH_ENABLED": "false",
			} {
				t.Run(k, func(t *testing.T) { t.Setenv(k, v); _, err := LoadForBootstrap(); require.Error(t, err) })
			}
		})
		t.Run("undersized per-user settlement cap", func(t *testing.T) {
			t.Setenv("BILLING_DURABLE_USAGE_SETTLEMENT_MAX_IN_FLIGHT_PER_USER", "191")
			_, err := LoadForBootstrap()
			require.ErrorContains(t, err, "in-flight limits must cover")
		})
		t.Run("no room to protect ordinary traffic", func(t *testing.T) {
			t.Setenv("GATEWAY_ADMISSION_INSTANCE_BURST_LIMIT", "511")
			_, err := LoadForBootstrap()
			require.ErrorContains(t, err, "must leave ordinary capacity")
		})
		t.Run("default profile is refused", func(t *testing.T) {
			t.Setenv("DEPLOYMENT_PROFILE", "default")
			_, err := LoadForBootstrap()
			require.ErrorContains(t, err, "require cluster profile")
		})
	})
	t.Run("automatic modes cannot reuse a legacy isolated grant", func(t *testing.T) {
		for _, env := range []string{
			"GATEWAY_ADMISSION_ADAPTIVE_USER_SLOT_BATCH_ENABLED",
			"BILLING_INFLIGHT_RESERVATION_ADAPTIVE_BATCH_ENABLED",
			"GATEWAY_ADMISSION_INSTANCE_BURST_LIMIT",
		} {
			t.Run(env, func(t *testing.T) {
				value := "true"
				if env == "GATEWAY_ADMISSION_INSTANCE_BURST_LIMIT" {
					value = "256"
				}
				t.Setenv(env, value)
				_, err := LoadForBootstrap()
				require.ErrorContains(t, err, "without a reserved tenant")
			})
		}
	})
	for _, c := range []struct{ name, env, value, want string }{
		{"unknown profile", "DEPLOYMENT_PROFILE", "typo", "deployment.profile"},
		{"no gateway gate", "GATEWAY_ADMISSION_ENABLED", "false", "requires standard mode, gateway admission"},
		{"no journal", "BILLING_DURABLE_USAGE_SETTLEMENT_ENABLED", "false", "requires standard mode, gateway admission"},
		{"no strict pricing", "BILLING_INFLIGHT_RESERVATION_FAIL_CLOSED_ON_UNPRICED", "false", "strict balance reservations"},
		{"undersized journal", "BILLING_DURABLE_USAGE_SETTLEMENT_MAX_IN_FLIGHT", "639", "in-flight limits must cover"},
		{"undersized tenant journal", "BILLING_DURABLE_USAGE_SETTLEMENT_MAX_IN_FLIGHT_PER_USER", "127", "in-flight limits must cover"},
		{"no connection for reserved publisher", "BILLING_DURABLE_USAGE_SETTLEMENT_POOL_MAX_OPEN_CONNS", "4", "reserved settlement publisher"},
		{"metrics disabled", "OPS_METRICS_ENABLED", "false", "requires authenticated instance metrics"},
		{"ambiguous Redis budget", "REDIS_POOL_TIMEOUT_MS", "0", "requires a positive redis.pool_timeout_ms"},
		{"generated TOTP key", "TOTP_ENCRYPTION_KEY", "", "requires a fixed TOTP_ENCRYPTION_KEY"},
		{"invalid TOTP key", "TOTP_ENCRYPTION_KEY", "invalid", "requires a fixed TOTP_ENCRYPTION_KEY"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv(c.env, c.value)
			_, err := LoadForBootstrap()
			require.ErrorContains(t, err, c.want)
		})
	}
}

func TestAdaptiveAdmissionQueueSettings(t *testing.T) {
	resetViperWithJWTSecret(t)
	for _, tc := range []struct {
		key string
		max int
	}{
		{"GATEWAY_ADMISSION_DISPATCH_QUEUE_WAIT_MS", 1000},
		{"GATEWAY_ADMISSION_USER_SLOT_QUEUE_WAIT_MS", 1000},
		{"BILLING_INFLIGHT_RESERVATION_ELIGIBILITY_QUEUE_WAIT_MS", 1000},
		{"BILLING_INFLIGHT_RESERVATION_HOLD_QUEUE_WAIT_MS", 1000},
		{"BILLING_INFLIGHT_RESERVATION_ADMISSION_QUEUE_BUDGET_MS", 2000},
	} {
		t.Run(tc.key, func(t *testing.T) {
			for _, invalid := range []int{-1, tc.max + 1} {
				t.Setenv(tc.key, strconv.Itoa(invalid))
				_, err := LoadForBootstrap()
				require.ErrorContains(t, err, "queue")
			}
			t.Setenv(tc.key, strconv.Itoa(tc.max))
			_, err := LoadForBootstrap()
			require.NoError(t, err)
		})
	}
}

func TestAdaptiveAdmissionQueueDefaultsAndRollback(t *testing.T) {
	resetViperWithJWTSecret(t)
	cfg, err := LoadForBootstrap()
	require.NoError(t, err)
	require.Equal(t, AdaptiveAdmissionWaits{
		Dispatch: 500 * time.Millisecond, UserSlot: 300 * time.Millisecond,
		Eligibility: 500 * time.Millisecond, Hold: 500 * time.Millisecond, Total: time.Second,
	}, cfg.AdaptiveAdmissionWaits())
	t.Setenv("GATEWAY_ADMISSION_DISPATCH_QUEUE_WAIT_MS", "200")
	t.Setenv("GATEWAY_ADMISSION_USER_SLOT_QUEUE_WAIT_MS", "100")
	t.Setenv("BILLING_INFLIGHT_RESERVATION_ELIGIBILITY_QUEUE_WAIT_MS", "100")
	t.Setenv("BILLING_INFLIGHT_RESERVATION_HOLD_QUEUE_WAIT_MS", "200")
	t.Setenv("BILLING_INFLIGHT_RESERVATION_ADMISSION_QUEUE_BUDGET_MS", "250")
	cfg, err = LoadForBootstrap()
	require.NoError(t, err)
	require.Equal(t, AdaptiveAdmissionWaits{
		Dispatch: 200 * time.Millisecond, UserSlot: 100 * time.Millisecond,
		Eligibility: 100 * time.Millisecond, Hold: 200 * time.Millisecond, Total: 250 * time.Millisecond,
	}, cfg.AdaptiveAdmissionWaits())
}

func TestAPIKeyStatsShardingRequiresRedisCluster(t *testing.T) {
	resetViperWithJWTSecret(t)
	cfg, err := LoadForBootstrap()
	require.NoError(t, err)
	require.False(t, cfg.Redis.ShardAPIKeyConcurrencyStats)
	t.Setenv("REDIS_SHARD_API_KEY_CONCURRENCY_STATS", "true")
	_, err = LoadForBootstrap()
	require.ErrorContains(t, err, "shard_api_key_concurrency_stats requires redis.mode=cluster")
	t.Setenv("REDIS_MODE", "cluster")
	t.Setenv("REDIS_CLUSTER_ADDRS", "redis-0.example.invalid:6379")
	cfg, err = LoadForBootstrap()
	require.NoError(t, err)
	require.True(t, cfg.Redis.ShardAPIKeyConcurrencyStats)
}
