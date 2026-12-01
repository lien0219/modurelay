package cryptorecharge

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"
)

// Managed OKX versions are immutable. A disabled or superseded profile can
// reconcile only the addresses already assigned to that profile.
func (c *Control) reconcile(ctx context.Context, s *Service) error {
	active, mode, err := c.active(ctx)
	if err != nil {
		return err
	}
	if err := c.flushCredits(ctx); err != nil && ctx.Err() == nil {
		slog.Warn("chain recharge: cache invalidation queued for retry")
	}
	_, _ = c.db.ExecContext(ctx, `DELETE FROM crypto_recharge_merchant_wakes WHERE (profile_id,digest) IN (
		SELECT profile_id,digest FROM crypto_recharge_merchant_wakes WHERE received_at<clock_timestamp()-interval '1 day' LIMIT 128)`)
	// Give invoice reconciliation and OKX reconciliation distinct budgets.
	merchantCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	merchantErr := c.reconcileMerchant(merchantCtx, s, active, mode)
	cancel()
	okxErr := c.reconcileOKX(ctx, s, active, mode)
	if merchantErr != nil {
		return merchantErr
	}
	return okxErr
}

func (c *Control) reconcileOKX(ctx context.Context, s *Service, active profile, mode string) error {
	if err := s.store.expire(ctx); err != nil {
		return err
	}
	rows, err := c.db.QueryContext(ctx, `SELECT id FROM crypto_recharge_profiles p WHERE p.provider='okx' AND
		(p.id=$1 AND $2 OR EXISTS(SELECT 1 FROM crypto_recharge_orders o WHERE o.profile_id=p.id)) ORDER BY p.id`, active.ID, mode != admissionOff)
	if err != nil {
		return err
	}
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err = rows.Scan(&id); err != nil {
			_ = rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	if err = rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()
	for _, id := range ids {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		p, err := c.profile(ctx, id)
		if err != nil {
			return err
		}
		isActive := id == active.ID && mode != admissionOff
		network, cancel := context.WithTimeout(ctx, 12*time.Second)
		err = c.reconcileOKXProfile(network, s, p, isActive)
		cancel()
		if err != nil {
			slog.Warn("chain recharge: read-only OKX reconciliation needs attention", "profile_id", id)
			if isActive {
				write, stop := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
				_, _ = c.db.ExecContext(write, `UPDATE crypto_recharge_profiles SET healthy=false WHERE id=$1`, id)
				stop()
			}
		}
	}
	return nil
}

func (c *Control) reconcileOKXProfile(ctx context.Context, s *Service, p profile, active bool) error {
	secrets, err := openProfile(c.root, p, p.sealed)
	if err != nil {
		return err
	}
	var pool []string
	var poolSince time.Time
	if active {
		pool, poolSince = secrets.Addresses, p.CreatedAt
		// A healthy profile has already scanned the pool and stored any
		// history found. The overlap covers the time spent in that check.
		if p.Healthy && p.CheckedAt != nil {
			poolSince = *p.CheckedAt
		}
	}
	repo := s.store
	repo.profileID = uuid.NullUUID{UUID: p.ID, Valid: true}
	source := c.okx(p, secrets)
	if err = repo.collectOKXDeposits(ctx, source, pool, poolSince); err != nil {
		return err
	}
	if err = s.settleOKX(ctx, repo); err != nil {
		return err
	}
	if !active {
		return nil
	}
	// Test readiness again after scanning the address history, not before.
	ready, min, err := source.verifiedPool(ctx, pool)
	if err != nil {
		return err
	}
	_, err = c.db.ExecContext(ctx, `UPDATE crypto_recharge_profiles SET checked_at=clock_timestamp(),healthy=$2,min_units=$3 WHERE id=$1`, p.ID, ready, min)
	return err
}

func (s *Service) settleOKX(ctx context.Context, repo store) error {
	candidates, err := repo.candidates(ctx)
	if err != nil {
		return err
	}
	for _, candidate := range candidates {
		credited, creditErr := repo.settle(ctx, candidate)
		if creditErr != nil {
			slog.Warn("chain recharge: OKX credit pending retry", "order_id", candidate.orderID)
			continue
		}
		if credited && s.invalidate != nil {
			cacheCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
			s.invalidate(cacheCtx, candidate.userID)
			cancel()
		}
	}
	return nil
}
