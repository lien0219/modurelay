package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/redis/go-redis/v9"
)

var errClusterDeploymentProfileRequired = errors.New("this writer requires deployment.profile=cluster; do not bypass the cluster cutover")

type gatewayAdmissionRepository struct {
	db             *sql.DB
	clusterProfile bool
}

// Run after migrations and before initializing application workers. The pin
// protects future starts of compatible binaries, not processes already serving
// or releases predating the pin. Initial activation requires a drained fleet.
func checkGatewayDeploymentProfile(ctx context.Context, db *sql.DB, profile config.DeploymentConfig) error {
	if profile.IsCluster() {
		return nil // checked under the policy lock when claiming capacity
	}
	var required bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM gateway_admission_policy WHERE singleton AND require_cluster_profile)`).Scan(&required); err != nil {
		return fmt.Errorf("check gateway deployment profile: %w", err)
	}
	if required {
		return errClusterDeploymentProfileRequired
	}
	return nil
}

func ProvideGatewayAdmission(ctx context.Context, db *sql.DB, cfg *config.Config, cache redis.UniversalClient) (*service.GatewayAdmission, error) {
	if !cfg.Gateway.Admission.Enabled {
		// Recheck close to opening the listener in case initialization took
		// a long time. First cutover must still drain old processes.
		check, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		return nil, checkGatewayDeploymentProfile(check, db, cfg.Deployment)
	}
	owner := os.Getenv("POD_UID")
	if owner == "" {
		owner, _ = os.Hostname()
	}
	cluster := cfg.Deployment.IsCluster()
	store := &gatewayAdmissionRepository{db: db, clusterProfile: cluster}
	claim := func(ctx context.Context) (*service.GatewayAdmission, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		// SIGTERM stops new attempts. Let an already-started, bounded claim
		// finish so an acknowledged grant can be returned during shutdown.
		attempt, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		return service.NewGatewayAdmission(attempt, cfg.Gateway.Admission, store, owner)
	}
	var runtime *service.GatewayAdmission
	var err error
	if cluster {
		if err := checkClusterGatewayCache(ctx, cache); err != nil {
			return nil, err
		}
		wait, cancel := context.WithTimeout(ctx, 90*time.Second)
		defer cancel()
		runtime, err = waitForGatewayAdmissionCapacity(wait, 2*time.Second, claim)
	} else {
		runtime, err = claim(ctx)
	}
	if err == nil {
		slog.Info("gateway admission capacity granted", "grant_id", runtime.GrantID(), "owner", owner,
			"regular", cfg.Gateway.Admission.InstanceRegularLimit, "reserved", cfg.Gateway.Admission.InstanceReservedLimit)
	}
	return runtime, err
}

// One startup-only check: steady-state /ready must not fan out to shared
// dependencies or drop the whole fleet during a database/Redis incident.
func checkClusterGatewayCache(parent context.Context, cache redis.UniversalClient) error {
	if cache == nil {
		return errors.New("cluster gateway requires shared Redis")
	}
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()
	// Before handing traffic to a new Pod, verify that it can authenticate to
	// every discovered primary, not only to a reachable Cluster seed.
	if cluster, ok := cache.(*redis.ClusterClient); ok {
		if err := cluster.ForEachMaster(ctx, func(ctx context.Context, node *redis.Client) error {
			return node.Ping(ctx).Err()
		}); err != nil {
			return fmt.Errorf("cluster gateway Redis primary check: %w", err)
		}
		return nil
	}
	if err := cache.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("cluster gateway Redis check: %w", err)
	}
	return nil
}

// Retry only an explicit pre-write capacity rejection during rollout. An
// unknown commit must never cause a second claim with a new grant identifier.
func waitForGatewayAdmissionCapacity(ctx context.Context, delay time.Duration, claim func(context.Context) (*service.GatewayAdmission, error)) (*service.GatewayAdmission, error) {
	for {
		gate, err := claim(ctx)
		if !errors.Is(err, service.ErrGatewayAdmissionCapacity) {
			return gate, err
		}
		timer := time.NewTimer(delay)
		select {
		case <-timer.C:
			if ctx.Err() == nil {
				continue
			}
		case <-ctx.Done():
			timer.Stop()
		}
		return nil, errors.Join(err, ctx.Err())
	}
}

func (r *gatewayAdmissionRepository) ClaimGatewayAdmission(ctx context.Context, id, owner string, cfg config.GatewayAdmissionConfig) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	if !cfg.Enabled || r.db == nil {
		return service.ErrGatewayAdmissionUnavailable
	}
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `SET LOCAL synchronous_commit = on`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO gateway_admission_policy(site_regular_limit,site_reserved_limit,reserved_user_id,require_cluster_profile)
        VALUES ($1,$2,$3,$4) ON CONFLICT (singleton) DO NOTHING`, cfg.SiteRegularLimit, cfg.SiteReservedLimit, cfg.ReservedUserID, r.clusterProfile); err != nil {
		return err
	}
	var regular, reserved int
	var reservedUser int64
	var pinned bool
	// Serialize grant creation and policy changes, never requests. Use a
	// subsequent statement so the budget query sees the last holder's commit.
	if err := tx.QueryRowContext(ctx, `SELECT site_regular_limit,site_reserved_limit,reserved_user_id,require_cluster_profile
        FROM gateway_admission_policy WHERE singleton FOR UPDATE`).Scan(&regular, &reserved, &reservedUser, &pinned); err != nil {
		return err
	}
	if pinned && !r.clusterProfile {
		return errClusterDeploymentProfileRequired
	}
	var usedRegular, usedReserved int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(sum(regular_slots),0),COALESCE(sum(reserved_slots),0)
		FROM gateway_admission_grants`).Scan(&usedRegular, &usedReserved); err != nil {
		return err
	}
	if regular != cfg.SiteRegularLimit || reserved != cfg.SiteReservedLimit || reservedUser != cfg.ReservedUserID || pinned != r.clusterProfile {
		if usedRegular != 0 || usedReserved != 0 {
			return service.ErrGatewayAdmissionPolicyMismatch
		}
		// Old policy may be replaced only after every grant was returned or
		// inspected and retired by an operator after proven fencing/drain.
		if _, err := tx.ExecContext(ctx, `UPDATE gateway_admission_policy SET site_regular_limit=$1,site_reserved_limit=$2,reserved_user_id=$3,require_cluster_profile=$4 WHERE singleton`, cfg.SiteRegularLimit, cfg.SiteReservedLimit, cfg.ReservedUserID, r.clusterProfile); err != nil {
			return err
		}
	}
	var priorRegular, priorReserved int
	var priorOwner string
	err = tx.QueryRowContext(ctx, `SELECT owner_label,regular_slots,reserved_slots FROM gateway_admission_grants WHERE grant_id=$1`, id).Scan(&priorOwner, &priorRegular, &priorReserved)
	if err == nil {
		if priorOwner != owner || priorRegular != cfg.InstanceRegularLimit || priorReserved != cfg.InstanceReservedLimit {
			return service.ErrGatewayAdmissionPolicyMismatch
		}
		return tx.Commit() // repeated acknowledgement of exactly the same grant
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if usedRegular+int64(cfg.InstanceRegularLimit) > int64(cfg.SiteRegularLimit) || usedReserved+int64(cfg.InstanceReservedLimit) > int64(cfg.SiteReservedLimit) {
		return service.ErrGatewayAdmissionCapacity
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO gateway_admission_grants(grant_id,owner_label,regular_slots,reserved_slots) VALUES ($1,$2,$3,$4)`, id, owner, cfg.InstanceRegularLimit, cfg.InstanceReservedLimit); err != nil {
		return err
	}
	// On uncertain commit the process must not accept work. Any retained row
	// remains allocated until a verified drain/fence, so it cannot be reused.
	return tx.Commit()
}

func (r *gatewayAdmissionRepository) ReleaseGatewayAdmission(ctx context.Context, id string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `SET LOCAL synchronous_commit = on`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM gateway_admission_grants WHERE grant_id=$1`, id); err != nil {
		return err
	}
	return tx.Commit()
}
