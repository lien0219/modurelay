package repository

import (
	"database/sql"
	"errors"
	"fmt"
	"sync"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/dbpoolstats"
	"github.com/lib/pq"
)

// Distinct from the auditing pool and the reporting replica. All three sides
// of the durable journal (publish, settle, health) share this fixed write pool.
var durableUsagePools sync.Map // primary *sql.DB -> durable settlement *sql.DB

func initDurableUsagePool(primary *sql.DB, cfg *config.Config) (func() error, error) {
	if !cfg.Billing.DurableUsageSettlement.PoolEnabled() {
		return nil, nil
	}
	limit := cfg.Billing.DurableUsageSettlement.PoolMaxOpenConns
	if limit <= 0 || primary == nil {
		return nil, errors.New("durable usage settlement requires a bounded primary write pool")
	}
	connector, err := pq.NewConnector(cfg.Database.DSNWithTimezone(cfg.Timezone) + " connect_timeout=5 application_name=modurelay-billing-settlement")
	if err != nil {
		return nil, fmt.Errorf("configure durable usage settlement pool: %w", err)
	}
	pool := sql.OpenDB(connector)
	pool.SetMaxOpenConns(limit)
	idle := cfg.Billing.DurableUsageSettlement.Workers + 1
	if _, reserved := cfg.DurableUsagePublisherLimits(); reserved > 0 {
		idle++
	}
	pool.SetMaxIdleConns(min(limit, max(2, idle)))
	settings := clampDBPoolSettings(cfg)
	pool.SetConnMaxLifetime(settings.ConnMaxLifetime)
	pool.SetConnMaxIdleTime(settings.ConnMaxIdleTime)
	if _, loaded := durableUsagePools.LoadOrStore(primary, pool); loaded {
		_ = pool.Close()
		return nil, errors.New("durable usage settlement pool already registered")
	}
	unregister := dbpoolstats.Register(primary, "billing_settlement", pool)
	var once sync.Once
	var closeErr error
	return func() error {
		once.Do(func() {
			unregister()
			durableUsagePools.CompareAndDelete(primary, pool)
			closeErr = pool.Close()
		})
		return closeErr
	}, nil
}
