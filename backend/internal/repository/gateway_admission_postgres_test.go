package repository

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestGatewayAdmissionPostgresKeepsNonExpiringGrantsWithinPolicy(t *testing.T) {
	ctx := context.Background()
	db := gatewayAdmissionPostgresFixture(t)
	db.SetMaxOpenConns(8)
	cfg := config.GatewayAdmissionConfig{Enabled: true, SiteRegularLimit: 370000, SiteReservedLimit: 60000, ReservedUserID: 42,
		InstanceRegularLimit: 37000, InstanceReservedLimit: 6000, RegularUserInstanceLimit: 1000}
	grants := make(chan string, 16)
	failed := make(chan error, 16)
	for range 16 {
		go func() {
			store := &gatewayAdmissionRepository{db: db}
			id := uuid.NewString()
			if err := store.ClaimGatewayAdmission(ctx, id, "fixture-pod", cfg); err != nil {
				failed <- err
				return
			}
			grants <- id
		}()
	}
	var ids []string
	for range 16 {
		select {
		case id := <-grants:
			ids = append(ids, id)
		case err := <-failed:
			require.ErrorIs(t, err, service.ErrGatewayAdmissionCapacity)
		}
	}
	require.Len(t, ids, 10)
	var normal, reserved int
	require.NoError(t, db.QueryRow(`SELECT sum(regular_slots),sum(reserved_slots) FROM gateway_admission_grants`).Scan(&normal, &reserved))
	require.Equal(t, 370000, normal)
	require.Equal(t, 60000, reserved)
	store := &gatewayAdmissionRepository{db: db}
	_, err := db.Exec(`UPDATE gateway_admission_grants SET created_at=now()-interval '30 days'`)
	require.NoError(t, err)
	require.ErrorIs(t, store.ClaimGatewayAdmission(ctx, uuid.NewString(), "unfenced", cfg), service.ErrGatewayAdmissionCapacity)
	changed := cfg
	changed.ReservedUserID++
	require.ErrorIs(t, store.ClaimGatewayAdmission(ctx, uuid.NewString(), "different-policy", changed), service.ErrGatewayAdmissionPolicyMismatch)
	require.NoError(t, store.ClaimGatewayAdmission(ctx, ids[0], "fixture-pod", cfg), "unchanged retry confirms same grant rather than allocating again")
	require.NoError(t, store.ReleaseGatewayAdmission(ctx, ids[0]))
	require.NoError(t, store.ReleaseGatewayAdmission(ctx, ids[0]))
	require.NoError(t, store.ClaimGatewayAdmission(ctx, uuid.NewString(), "after-drain", cfg))
}

func gatewayAdmissionPostgresFixture(t *testing.T) *sql.DB {
	t.Helper()
	db := monitoringTestDB(t)
	for _, name := range []string{"312_gateway_admission_budget.sql", "313_gateway_admission_cluster_profile.sql"} {
		migration, err := migrations.FS.ReadFile(name)
		require.NoError(t, err)
		_, err = db.ExecContext(context.Background(), string(migration))
		require.NoError(t, err, name)
	}
	return db
}

func TestGatewayAdmissionPostgresClusterPinDoesNotDisappearOnDrain(t *testing.T) {
	db := gatewayAdmissionPostgresFixture(t)
	ctx := context.Background()
	cfg := config.GatewayAdmissionConfig{Enabled: true, SiteRegularLimit: 8, InstanceRegularLimit: 4, RegularUserInstanceLimit: 2}
	legacy := &gatewayAdmissionRepository{db: db}
	cluster := &gatewayAdmissionRepository{db: db, clusterProfile: true}
	baseline := &config.Config{}
	_, err := ProvideGatewayAdmission(ctx, db, baseline, nil)
	require.NoError(t, err, "same binary can start with the default profile on an unpinned writer")
	old := uuid.NewString()
	require.NoError(t, legacy.ClaimGatewayAdmission(ctx, old, "prior-canary", cfg))
	first := uuid.NewString()
	require.ErrorIs(t, cluster.ClaimGatewayAdmission(ctx, first, "first-cluster-pod", cfg), service.ErrGatewayAdmissionPolicyMismatch)
	require.NoError(t, legacy.ReleaseGatewayAdmission(ctx, old))
	require.NoError(t, cluster.ClaimGatewayAdmission(ctx, first, "first-cluster-pod", cfg))
	require.ErrorIs(t, legacy.ClaimGatewayAdmission(ctx, uuid.NewString(), "stale-canary", cfg), errClusterDeploymentProfileRequired)
	_, err = ProvideGatewayAdmission(ctx, db, baseline, nil)
	require.ErrorIs(t, err, errClusterDeploymentProfileRequired, "disabled admission cannot bypass a pinned writer")
	require.NoError(t, cluster.ReleaseGatewayAdmission(ctx, first))
	require.ErrorIs(t, checkGatewayDeploymentProfile(ctx, db, baseline.Deployment), errClusterDeploymentProfileRequired)

	// A planned resize can still occur in cluster mode after all grants have
	// been safely returned. Dropping back to the default profile cannot.
	cfg.SiteRegularLimit = 12
	resized := uuid.NewString()
	require.NoError(t, cluster.ClaimGatewayAdmission(ctx, resized, "after-drain", cfg))
	require.NoError(t, cluster.ReleaseGatewayAdmission(ctx, resized))
	require.ErrorIs(t, checkGatewayDeploymentProfile(ctx, db, baseline.Deployment), errClusterDeploymentProfileRequired)
}

func TestGatewayAdmissionPostgresRolloutWaitsForRealRelease(t *testing.T) {
	db := gatewayAdmissionPostgresFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cfg := config.GatewayAdmissionConfig{Enabled: true, SiteRegularLimit: 4, InstanceRegularLimit: 4, RegularUserInstanceLimit: 2}
	store := &gatewayAdmissionRepository{db: db, clusterProfile: true}
	incumbent, err := service.NewGatewayAdmission(ctx, cfg, store, "old-pod")
	require.NoError(t, err)
	busy := make(chan struct{}, 1)
	picked := make(chan *service.GatewayAdmission, 1)
	failures := make(chan error, 1)
	go func() {
		g, err := waitForGatewayAdmissionCapacity(ctx, 10*time.Millisecond, func(ctx context.Context) (*service.GatewayAdmission, error) {
			gate, err := service.NewGatewayAdmission(ctx, cfg, store, "surge-pod")
			if err != nil {
				select {
				case busy <- struct{}{}:
				default:
				}
			}
			return gate, err
		})
		if err != nil {
			failures <- err
			return
		}
		picked <- g
	}()
	select {
	case <-busy:
	case <-ctx.Done():
		t.Fatal("new pod did not encounter exhausted capacity")
	}
	var live int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT count(*) FROM gateway_admission_grants`).Scan(&live))
	require.Equal(t, 1, live)
	done, err := incumbent.Acquire(123, 0)
	require.NoError(t, err)
	require.ErrorIs(t, incumbent.Close(ctx), service.ErrGatewayAdmissionNotDrained)
	done()
	require.NoError(t, incumbent.Close(ctx))
	select {
	case gate := <-picked:
		require.NoError(t, gate.Close(ctx))
	case err := <-failures:
		t.Fatal(err)
	case <-ctx.Done():
		t.Fatal("new pod did not obtain capacity after drain")
	}
}
