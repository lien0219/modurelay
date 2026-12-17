package setup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/repository"
)

// BootstrapDatabaseFromEnv is a one-shot managed-deployment entrypoint. It
// reuses the canonical migration and empty-database admin bootstrap, but never
// opens a setup listener, writes a Pod-local config, or logs generated credentials.
func BootstrapDatabaseFromEnv() error {
	admin := AdminConfig{Email: strings.TrimSpace(os.Getenv("ADMIN_EMAIL")), Password: os.Getenv("ADMIN_PASSWORD")}
	if admin.Email == "" || strings.TrimSpace(admin.Password) == "" {
		return errors.New("database bootstrap requires ADMIN_EMAIL and ADMIN_PASSWORD from a managed secret")
	}
	cfg, err := config.LoadForBootstrap()
	if err != nil {
		return err
	}
	db, err := sql.Open("postgres", cfg.Database.DSNWithTimezone(cfg.Timezone)+" connect_timeout=5")
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(2)
	timeout := (&SetupConfig{MigrationTimeoutSeconds: getEnvIntOrDefault("SETUP_MIGRATION_TIMEOUT_SECONDS", 600)}).migrationTimeout()
	migrateCtx, cancelMigrate := context.WithTimeout(context.Background(), timeout)
	err = repository.ApplyMigrations(migrateCtx, db)
	cancelMigrate()
	if err != nil {
		return fmt.Errorf("initialize schema: %w", err)
	}
	adminCtx, cancelAdmin := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelAdmin()
	created, reason, err := bootstrapAdminUser(adminCtx, db, &SetupConfig{Admin: admin})
	if err != nil {
		return fmt.Errorf("bootstrap first admin: %w", err)
	}
	if !created && reason == adminBootstrapReasonUsersExistWithoutAdmin {
		return errors.New("database has users but no admin; automatic bootstrap will not change existing users")
	}
	logger.LegacyPrintf("setup", "database bootstrap complete (initial admin created: %t)", created)
	return nil
}
