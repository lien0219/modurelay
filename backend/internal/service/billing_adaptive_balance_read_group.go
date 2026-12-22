package service

import (
	"context"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
)

// Only already-runnable read turns share a SQL statement, and each user ID
// still gets its own decision. This bound adds no per-wallet authorization.
const DurableBalanceReadMaxUsers = 16

type durableBalanceReadGroupStore interface {
	// GetBalancesForAdmission reads the writer. Omitted IDs are absent/deleted
	// users, not zero balances. An error invalidates the entire statement.
	GetBalancesForAdmission(context.Context, []int64) (map[int64]float64, error)
}

func readOnlyDurableBalanceTurn(jobs []*durableBalanceBatchJob) bool {
	for _, job := range jobs {
		if job.hold.ReservationID != "" {
			return false
		}
	}
	return true
}

func (b *adaptiveBalanceBatch) runReadGroup(store durableBalanceReadGroupStore, turns []tenantBatchTurn[*durableBalanceBatchJob]) {
	if b.ctx.Err() != nil {
		return
	}
	var remaining int
	for i := range turns {
		jobs := turns[i].jobs
		live := jobs[:0]
		for _, job := range jobs {
			if job.claimAdaptive() {
				live = append(live, job)
			}
		}
		clear(jobs[len(live):])
		turns[i].jobs = live
		remaining += len(live)
	}
	if remaining == 0 {
		return
	}

	permit, err := b.service.durableBalanceAdmission.acquireReadGroup(b.ctx)
	if err != nil {
		b.rejectReadGroup(turns, err)
		return
	}
	defer permit.release()

	var ids [DurableBalanceReadMaxUsers]int64
	n, items := 0, 0
	for i := range turns {
		turn := &turns[i]
		turn.jobs = liveDurableBalanceBatch(turn.jobs)
		if len(turn.jobs) > 0 {
			ids[n] = turn.tenant.user.id
			n++
			items += len(turn.jobs)
		}
	}
	if n == 0 {
		return
	}

	circuit, err := b.service.circuitBreaker.begin(b.ctx)
	if err != nil {
		b.rejectReadGroup(turns, err)
		return
	}
	billingInflightCounters.batchEligibilityGroups.Add(1)
	billingInflightCounters.batchEligibilityItems.Add(uint64(items))
	loadCtx, cancel := context.WithTimeout(b.ctx, balanceLoadTimeout)
	started := time.Now()
	balances, err := store.GetBalancesForAdmission(loadCtx, ids[:n])
	ObserveDurableBalanceAdmission(durableBalanceEligibilityRead, time.Since(started))
	cancel()
	callerErr := eligibilityReadGroupCallerError(b.ctx, turns)
	if callerErr == nil {
		b.dispatch.observe(dispatchRead, started, err)
	}
	circuit.finish(err, callerErr) // once per dependency operation, not per tenant
	if callerErr != nil {
		return // all callers abandoned the read or the worker is shutting down
	}
	if err != nil {
		logger.LegacyPrintf("service.billing_cache", "ALERT: primary wallet eligibility batch failed (users=%d): %v", n, err)
		b.rejectReadGroup(turns, ErrBillingServiceUnavailable.WithCause(err))
		return
	}
	for _, turn := range turns {
		if len(turn.jobs) == 0 {
			continue
		}
		userID := turn.tenant.user.id
		balance, found := balances[userID]
		var decision error
		if !found {
			decision = ErrInsufficientBalance
		} else {
			decision = b.service.primaryBalanceDecision(userID, balance, nil)
		}
		for _, job := range turn.jobs {
			b.deliver(job, durableBalanceBatchResult{allowed: decision == nil, err: decision})
		}
	}
}

func eligibilityReadGroupCallerError(ctx context.Context, turns []tenantBatchTurn[*durableBalanceBatchJob]) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, turn := range turns {
		for _, job := range turn.jobs {
			if job.ctx.Err() == nil {
				return nil
			}
		}
	}
	return context.Canceled
}

func (b *adaptiveBalanceBatch) rejectReadGroup(turns []tenantBatchTurn[*durableBalanceBatchJob], err error) {
	for _, turn := range turns {
		for _, job := range turn.jobs {
			b.deliver(job, durableBalanceBatchResult{err: err})
		}
	}
}
