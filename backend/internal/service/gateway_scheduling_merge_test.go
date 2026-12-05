//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestGatewaySinglePlatformSnapshotRetainsHealthScoring(t *testing.T) {
	cfg := &config.Config{}
	cache := &snapshotHydrationCache{snapshot: []*Account{{
		ID: 901, Platform: PlatformAnthropic, Status: StatusActive, Schedulable: true,
	}}}
	health := &accountHealthCacheStub{snapshots: map[int64]*AccountHealthSnapshot{
		901: {Score: 37, State: AccountHealthStateDegraded},
	}}
	svc := &GatewayService{
		cfg:               cfg,
		schedulerSnapshot: NewSchedulerSnapshotService(cache, nil, nil, nil, cfg),
		rateLimitService:  newAccountHealthRateLimitService(health, true),
	}
	accounts, err := svc.listSchedulableAccountsSinglePlatform(context.Background(), nil, PlatformAnthropic, true)
	require.NoError(t, err)
	require.Len(t, accounts, 1)
	require.Equal(t, float64(37), accountSchedulingHealthScore(&accounts[0]))
}
