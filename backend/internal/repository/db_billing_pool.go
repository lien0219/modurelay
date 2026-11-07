package repository

import (
	"database/sql"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/billingpool"
	"github.com/Wei-Shaw/sub2api/internal/pkg/dbpoolstats"
	"github.com/lib/pq"
)

const (
	billingBackgroundDefaultMaxConns = 2
	billingBackgroundHardMaxConns    = 4
)

func initBillingBackgroundPool(primary *sql.DB, cfg *config.Config) (func() error, error) {
	// Audit scans and evidence writes cannot compete for gateway connections.
	// Keep the same writer DSN; reporting replicas cannot own audit checkpoints.
	dsn := cfg.Database.DSNWithTimezone(cfg.Timezone) + " connect_timeout=5 application_name=modurelay-billing-background"
	connector, err := pq.NewConnector(dsn)
	if err != nil {
		return nil, fmt.Errorf("configure billing-background database pool: %w", err)
	}
	maxConns := billingBackgroundDefaultMaxConns
	if configured, err := strconv.Atoi(strings.TrimSpace(os.Getenv("OPS_BILLING_BACKGROUND_MAX_CONNECTIONS"))); err == nil && configured > 0 {
		maxConns = min(configured, billingBackgroundHardMaxConns)
	}
	background := sql.OpenDB(connector)
	background.SetMaxOpenConns(maxConns)
	background.SetMaxIdleConns(min(maxConns, billingBackgroundDefaultMaxConns))
	background.SetConnMaxLifetime(30 * time.Minute)
	background.SetConnMaxIdleTime(5 * time.Minute)
	cleanup, err := billingpool.Register(primary, background)
	if err != nil {
		_ = background.Close()
		return nil, err
	}
	unregister := dbpoolstats.Register(primary, "billing_background", background)
	return func() error { unregister(); return cleanup() }, nil
}
