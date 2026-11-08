package service

import (
	"context"
	"time"
)

// billingContext is cancelled when collection stops, including during a blocked
// reconciliation. Test collectors built without Start retain a background context.
func (c *OpsMetricsCollector) billingContext() context.Context {
	if c == nil {
		return context.Background()
	}
	c.lifecycleMu.Lock()
	defer c.lifecycleMu.Unlock()
	if c.billingCtx != nil {
		return c.billingCtx
	}
	return context.Background()
}

// Every process runs the same worker. PostgreSQL decides which audit may
// advance; local timers only keep backlog work independent of UI sampling.
func (c *OpsMetricsCollector) billingLoop() {
	for {
		select {
		case <-c.stopCh:
			return
		default:
		}
		delay := c.reconcileBillingUsage()
		if delay <= 0 {
			delay = 15 * time.Second
		}
		timer := time.NewTimer(delay)
		select {
		case <-c.stopCh:
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}
