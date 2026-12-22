package repository

import (
	"database/sql"
	"errors"
	"fmt"
	"sync"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/dbpoolstats"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

// Optional writer-only slice of the same connection budget. Register it before
// constructing services and pin the handle for their entire lifetime. No
// checkout, lookup or connection to a read replica on the request path.
var admissionPools sync.Map // primary *sql.DB -> admission *sql.DB

func (r *userRepository) BalanceAdmissionRepository() service.UserRepository {
	primary, ok := r.sql.(*sql.DB)
	if !ok || primary == nil {
		return nil
	}
	v, _ := admissionPools.Load(primary)
	pool, ok := v.(*sql.DB)
	if !ok || pool == nil || pool == primary {
		return nil
	}
	return newUserRepositoryWithSQL(dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, pool))), pool)
}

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
	idle := cfg.Billing.DurableUsageSettlement.Workers + 1
	if _, reserved := cfg.DurableUsagePublisherLimits(); reserved > 0 {
		idle++
	}
	closeSettlement, err := registerWriterPool(primary, cfg, &durableUsagePools, "billing_settlement", limit, min(limit, max(2, idle)))
	if err != nil {
		return nil, err
	}
	size := cfg.Billing.InflightReservation.AdmissionPoolMaxOpenConns
	if size == 0 {
		return closeSettlement, nil
	}
	if size < 4 || size > 32 || size > cfg.PrimaryBusinessMaxOpenConns() {
		_ = closeSettlement()
		return nil, errors.New("invalid balance admission pool budget")
	}
	closeAdmission, err := registerWriterPool(primary, cfg, &admissionPools, "billing_admission", size, size)
	if err != nil {
		_ = closeSettlement()
		return nil, err
	}
	return func() error { return errors.Join(closeAdmission(), closeSettlement()) }, nil
}

func registerWriterPool(primary *sql.DB, cfg *config.Config, registry *sync.Map, role string, limit, idle int) (func() error, error) {
	app := "modurelay-billing-settlement"
	if role == "billing_admission" {
		app = "modurelay-billing-admission"
	}
	connector, err := pq.NewConnector(cfg.Database.DSNWithTimezone(cfg.Timezone) + " connect_timeout=5 application_name=" + app)
	if err != nil {
		return nil, fmt.Errorf("configure %s pool: %w", role, err)
	}
	pool := sql.OpenDB(connector)
	pool.SetMaxOpenConns(limit)
	pool.SetMaxIdleConns(idle)
	settings := clampDBPoolSettings(cfg)
	pool.SetConnMaxLifetime(settings.ConnMaxLifetime)
	pool.SetConnMaxIdleTime(settings.ConnMaxIdleTime)
	if _, loaded := registry.LoadOrStore(primary, pool); loaded {
		_ = pool.Close()
		return nil, fmt.Errorf("%s pool already registered", role)
	}
	unregister := dbpoolstats.Register(primary, role, pool)
	var once sync.Once
	var closeErr error
	return func() error {
		once.Do(func() {
			unregister()
			registry.CompareAndDelete(primary, pool)
			closeErr = pool.Close()
		})
		return closeErr
	}, nil
}
