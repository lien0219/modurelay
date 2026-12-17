package service

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

type gatewayAdmissionStoreProbe struct {
	claims   atomic.Int32
	releases atomic.Int32
}

func (s *gatewayAdmissionStoreProbe) ClaimGatewayAdmission(_ context.Context, _, _ string, _ config.GatewayAdmissionConfig) error {
	s.claims.Add(1)
	return nil
}
func (s *gatewayAdmissionStoreProbe) ReleaseGatewayAdmission(_ context.Context, _ string) error {
	s.releases.Add(1)
	return nil
}

func gatewayAdmissionFixtureConfig() config.GatewayAdmissionConfig {
	return config.GatewayAdmissionConfig{Enabled: true, SiteRegularLimit: 4, SiteReservedLimit: 3, ReservedUserID: 60,
		InstanceRegularLimit: 4, InstanceReservedLimit: 3, RegularUserInstanceLimit: 2}
}

func TestGatewayAdmissionIsolatesHotUserAndDrainsBeforeReturningGrant(t *testing.T) {
	ctx := context.Background()
	store := &gatewayAdmissionStoreProbe{}
	g, err := NewGatewayAdmission(ctx, gatewayAdmissionFixtureConfig(), store, "test-pod")
	require.NoError(t, err)
	var release []func()
	for range 3 {
		r, err := g.Acquire(60)
		require.NoError(t, err)
		release = append(release, r)
	}
	_, err = g.Acquire(60)
	require.ErrorIs(t, err, ErrGatewayAdmissionBusy, "reserved tenant may not borrow normal capacity")
	for range 2 {
		r, err := g.Acquire(41)
		require.NoError(t, err)
		release = append(release, r)
	}
	_, err = g.Acquire(41)
	require.ErrorIs(t, err, ErrGatewayAdmissionTenantBusy)
	r, err := g.Acquire(42)
	require.NoError(t, err, "a second tenant has normal capacity while two others are hot")
	release = append(release, r)
	require.EqualValues(t, 1, store.claims.Load(), "no SQL/Redis call per request")
	require.ErrorIs(t, g.Close(ctx), ErrGatewayAdmissionNotDrained)
	require.Zero(t, store.releases.Load())
	_, err = g.Acquire(43)
	require.ErrorIs(t, err, ErrGatewayAdmissionUnavailable)
	for _, done := range release {
		done()
		done()
	}
	require.NoError(t, g.Close(ctx))
	require.NoError(t, g.Close(ctx))
	require.EqualValues(t, 1, store.releases.Load())
}

func TestGatewayAdmissionConcurrentAttemptsCannotOversubscribe(t *testing.T) {
	ctx := context.Background()
	cfg := gatewayAdmissionFixtureConfig()
	g, err := NewGatewayAdmission(ctx, cfg, &gatewayAdmissionStoreProbe{}, "test-pod")
	require.NoError(t, err)
	var wg sync.WaitGroup
	admitted := make(chan func(), 128)
	for i := range 128 {
		wg.Go(func() {
			userID := int64(41 + i%2)
			if i%4 == 0 {
				userID = 60
			}
			if done, err := g.Acquire(userID); err == nil {
				admitted <- done
			}
		})
	}
	wg.Wait()
	close(admitted)
	snap := g.Snapshot()
	require.EqualValues(t, 4, snap.RegularActive)
	require.EqualValues(t, 3, snap.ReservedActive)
	for done := range admitted {
		done()
	}
	require.NoError(t, g.Close(ctx))
}
