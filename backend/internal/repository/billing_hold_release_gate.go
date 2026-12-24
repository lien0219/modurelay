package repository

import (
	"context"
	"sync"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

// Only committed terminal proofs enter this gate. A lone caller does not wait
// for a batch. While the primary is checking one wallet, other callers for
// that wallet collect into ONE bounded next group. They share the next exact
// SUM and lock acquisition, never a cached total or another wallet's result.
// The database remains authoritative across replicas. Overflow, cancellation
// or an unknown SQL outcome leaves the durable receipts for the sweeper.
type holdReleaseGate struct {
	mu      sync.Mutex
	wallets map[int64]*releaseGroup
}
type releaseGroup struct {
	ready   chan struct{}
	done    chan struct{}
	waiters int
	next    *releaseGroup
	ids     []string
	result  releaseResult
}
type releaseResult struct {
	err        error
	individual map[string]error
}

func newReleaseGroup() *releaseGroup {
	return &releaseGroup{ready: make(chan struct{}, 1), done: make(chan struct{})}
}

// A buffered baton elects a single caller to execute each group. If all
// waiters cancel before the handoff the next group is simply discarded: the
// proofs are already durable. There is no permanent worker per wallet.
func (g *holdReleaseGate) submit(ctx context.Context, uid int64, ids []string, apply func(context.Context, int64, []string) releaseResult) error {
	if len(ids) == 0 || len(ids) > service.DurableAdaptiveBalanceBatchMaxItems {
		return errHoldNotReleased
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	g.mu.Lock()
	if g.wallets == nil {
		g.wallets = make(map[int64]*releaseGroup)
	}
	current := g.wallets[uid]
	if current == nil {
		current = newReleaseGroup()
		g.wallets[uid] = current
		current.ready <- struct{}{}
	} else {
		if current.next == nil {
			current.next = newReleaseGroup()
		}
		current = current.next
	}
	if len(current.ids)+len(ids) > service.DurableAdaptiveBalanceBatchMaxItems {
		g.mu.Unlock()
		return service.ErrDurableBalanceWalletLockBusy
	}
	current.ids = append(current.ids, ids...)
	current.waiters++
	g.mu.Unlock()
	select {
	case <-ctx.Done():
		g.mu.Lock()
		current.waiters--
		if current.waiters == 0 && g.wallets[uid] == current {
			g.advance(uid, current)
		}
		g.mu.Unlock()
		return ctx.Err()
	case <-current.ready:
		// The group is sealed before the baton is sent; new callers can
		// only join its successor. No database I/O under the gate mutex.
		func() {
			current.result.err = errHoldNotReleased
			defer func() {
				g.mu.Lock()
				g.advance(uid, current)
				g.mu.Unlock()
				close(current.done)
			}()
			current.result = apply(ctx, uid, current.ids)
		}()
	case <-current.done:
	}
	if current.result.err != nil {
		return current.result.err
	}
	if current.result.individual != nil {
		for _, id := range ids {
			err, ok := current.result.individual[id]
			if !ok {
				return errHoldNotReleased
			}
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func (g *holdReleaseGate) advance(uid int64, group *releaseGroup) {
	if group.next != nil && group.next.waiters > 0 {
		g.wallets[uid] = group.next
		group.next.ready <- struct{}{}
	} else {
		delete(g.wallets, uid)
	}
}

func (r *userRepository) applyProofGroup(ctx context.Context, uid int64, ids []string) releaseResult {
	// A lost ACK can produce identical callers for the same proof. Pass a
	// set to PostgreSQL so that its cardinality check remains meaningful.
	if len(ids) > 1 {
		seen := make(map[string]struct{}, len(ids))
		unique := ids[:0]
		for _, id := range ids {
			if _, ok := seen[id]; !ok {
				unique = append(unique, id)
				seen[id] = struct{}{}
			}
		}
		ids = unique
	}
	err := r.applyReleaseProofs(ctx, uid, ids, true)
	if len(ids) < 2 || (err != errHoldQuarantined && err != errHoldNotReleased) {
		return releaseResult{err: err}
	}
	// A committed mixed group can contain a released sibling, an active
	// job and a quarantined proof. Never report one sibling's status for all.
	rows, err := r.sql.QueryContext(ctx, `SELECT reservation_id,coalesce(outcome,'pending'),conflict_at IS NOT NULL
        FROM billing_balance_release_proofs WHERE user_id=$1 AND reservation_id=ANY($2::uuid[])`, uid, pq.Array(ids))
	if err != nil {
		return releaseResult{err: err}
	}
	defer func() { _ = rows.Close() }()
	outcomes := make(map[string]error, len(ids))
	for rows.Next() {
		var id, outcome string
		var conflict bool
		if err = rows.Scan(&id, &outcome, &conflict); err != nil {
			return releaseResult{err: err}
		}
		switch {
		case conflict:
			outcomes[id] = errHoldQuarantined
		case outcome == "released":
			outcomes[id] = nil
		default:
			outcomes[id] = errHoldNotReleased
		}
	}
	return releaseResult{err: rows.Err(), individual: outcomes}
}
