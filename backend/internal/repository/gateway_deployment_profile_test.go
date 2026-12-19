package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestGatewayAdmissionCapacityRetryDoesNotRetryUncertainWrites(t *testing.T) {
	ambiguous := errors.New("commit acknowledgement was lost")
	attempts := 0
	_, err := waitForGatewayAdmissionCapacity(context.Background(), time.Millisecond, func(context.Context) (*service.GatewayAdmission, error) {
		attempts++
		if attempts == 1 {
			return nil, service.ErrGatewayAdmissionCapacity
		}
		return nil, ambiguous
	})
	require.ErrorIs(t, err, ambiguous)
	require.Equal(t, 2, attempts, "only explicit capacity exhaustion may be retried")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	attempts = 0
	_, err = waitForGatewayAdmissionCapacity(ctx, time.Minute, func(context.Context) (*service.GatewayAdmission, error) {
		attempts++
		cancel()
		return nil, service.ErrGatewayAdmissionCapacity
	})
	require.ErrorIs(t, err, context.Canceled)
	require.Equal(t, 1, attempts)
}

func TestGatewayClusterRedisOptionsBoundCommandConnections(t *testing.T) {
	cfg := config.Config{Redis: config.RedisConfig{PoolSize: 32, PoolTimeoutMilliseconds: 250}}
	ordinary := buildRedisOptions(&cfg)
	require.Equal(t, 0, ordinary.MaxActiveConns, "do not alter the default low-load pool behavior")
	cfg.Deployment.Profile = config.DeploymentProfileCluster
	standalone := buildRedisOptions(&cfg)
	cluster := buildRedisClusterOptions(&cfg)
	require.Equal(t, 32, standalone.MaxActiveConns)
	require.Equal(t, 32, cluster.MaxActiveConns, "applies to every discovered node")
	require.Equal(t, 250*time.Millisecond, standalone.PoolTimeout)
	require.Equal(t, standalone.PoolTimeout, cluster.PoolTimeout)
	require.Equal(t, 8, cluster.MaxConcurrentDials)
	require.True(t, cluster.ContextTimeoutEnabled)
	require.False(t, cluster.ReadOnly)
}

func TestGatewayClusterCacheStartupRequiresWorkingRedis(t *testing.T) {
	server := miniredis.RunT(t)
	server.RequireAuth("redis-test-only")
	client := redis.NewClient(&redis.Options{Addr: server.Addr(), Password: "redis-test-only", MaxRetries: -1})
	t.Cleanup(func() { _ = client.Close() })
	require.NoError(t, checkClusterGatewayCache(context.Background(), client))
	bad := redis.NewClient(&redis.Options{Addr: server.Addr(), Password: "invalid", MaxRetries: -1})
	t.Cleanup(func() { _ = bad.Close() })
	cfg := &config.Config{Deployment: config.DeploymentConfig{Profile: config.DeploymentProfileCluster}, Gateway: config.GatewayConfig{
		Admission: config.GatewayAdmissionConfig{Enabled: true, SiteRegularLimit: 4, InstanceRegularLimit: 4, RegularUserInstanceLimit: 2},
	}}
	_, err := ProvideGatewayAdmission(context.Background(), nil, cfg, bad)
	require.ErrorContains(t, err, "cluster gateway Redis check", "a bad Redis endpoint must fail before claiming writer capacity")
}
