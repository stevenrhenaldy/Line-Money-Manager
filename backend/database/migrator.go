package database

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// MigrationStatus describes the execution state of an embedded SQL migration.
type MigrationStatus struct {
	Version   string
	Applied   bool
	AppliedAt *time.Time
}

const migrationAdvisoryLockID int64 = 72839401

// ErrLegacySchema is returned when the database still has the integer-key schema from
// migrations 001-016. The UUID schema cannot be applied on top of it; see docs/UUID_MIGRATION.md.
var ErrLegacySchema = errors.New("legacy integer-ID database detected; follow docs/UUID_MIGRATION.md")

// legacyMigrationNames are the migration files of the integer-key schema.
var legacyMigrationNames = map[string]bool{
	"001_init.sql":                        true,
	"002_timezone_numeric_currencies.sql": true,
	"003_user_custom_categories.sql":      true,
	"004_transaction_invoice_number.sql":  true,
	"005_budgets_recurring_invoices.sql":  true,
	"006_invoice_draws.sql":               true,
	"007_transaction_tags.sql":            true,
	"008_user_carrier_code.sql":           true,
	"009_merchant_category_rules.sql":     true,
	"010_debts_iou_ledger.sql":            true,
	"011_ledgers.sql":                     true,
	"012_line_ledger.sql":                 true,
	"013_whole_unit_currencies.sql":       true,
	"014_ledger_hide_cents.sql":           true,
	"015_user_chat_menu.sql":              true,
	"016_notes.sql":                       true,
}

// CheckNotLegacy fails with ErrLegacySchema when the database holds the integer-key
// schema: either schema_migrations lists a legacy migration file, or users.id is an
// integer column. It only reads, so a legacy database is left untouched.
func CheckNotLegacy(ctx context.Context, db *gorm.DB) error {
	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("postgres underlying db: %w", err)
	}
	return checkNotLegacy(ctx, sqlDB)
}

func checkNotLegacy(ctx context.Context, db dbExecutor) error {
	var hasMigrations int
	rows, err := db.QueryContext(ctx, `SELECT count(*) FROM information_schema.tables WHERE table_schema = current_schema() AND table_name = 'schema_migrations'`)
	if err != nil {
		return fmt.Errorf("inspect schema_migrations: %w", err)
	}
	if rows.Next() {
		if err := rows.Scan(&hasMigrations); err != nil {
			rows.Close()
			return fmt.Errorf("inspect schema_migrations: %w", err)
		}
	}
	rows.Close()

	if hasMigrations > 0 {
		applied, err := loadAppliedMigrations(ctx, db)
		if err != nil {
			return err
		}
		for name := range applied {
			if legacyMigrationNames[name] {
				return ErrLegacySchema
			}
		}
	}

	var idType string
	rows, err = db.QueryContext(ctx, `SELECT data_type FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = 'users' AND column_name = 'id'`)
	if err != nil {
		return fmt.Errorf("inspect users.id: %w", err)
	}
	if rows.Next() {
		if err := rows.Scan(&idType); err != nil {
			rows.Close()
			return fmt.Errorf("inspect users.id: %w", err)
		}
	}
	rows.Close()
	if idType == "integer" || idType == "bigint" || idType == "smallint" {
		return ErrLegacySchema
	}
	return nil
}

type dbExecutor interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// EnsureMigrationsTable creates schema_migrations if it does not already exist.
func EnsureMigrationsTable(ctx context.Context, db *sql.DB) error {
	return ensureMigrationsTable(ctx, db)
}

func ensureMigrationsTable(ctx context.Context, db dbExecutor) error {
	const query = `
CREATE TABLE IF NOT EXISTS schema_migrations (
	version VARCHAR(255) PRIMARY KEY,
	applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);`
	if _, err := db.ExecContext(ctx, query); err != nil {
		return fmt.Errorf("ensure schema_migrations table: %w", err)
	}
	return nil
}

// MigrateUp executes all pending embedded SQL migrations in lexicographical order.
func MigrateUp(ctx context.Context, db *gorm.DB) ([]string, error) {
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("postgres underlying db: %w", err)
	}

	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		return nil, fmt.Errorf("acquire migration connection: %w", err)
	}
	defer func() {
		_, _ = conn.ExecContext(context.Background(), "SELECT pg_advisory_unlock($1)", migrationAdvisoryLockID)
		_ = conn.Close()
	}()

	if _, err := conn.ExecContext(ctx, "SELECT pg_advisory_lock($1)", migrationAdvisoryLockID); err != nil {
		return nil, fmt.Errorf("acquire migration advisory lock: %w", err)
	}

	// Refuse before anything is created or applied, so a legacy database stays unchanged.
	if err := checkNotLegacy(ctx, conn); err != nil {
		return nil, err
	}

	if err := ensureMigrationsTable(ctx, conn); err != nil {
		return nil, err
	}

	applied, err := loadAppliedMigrations(ctx, conn)
	if err != nil {
		return nil, err
	}

	files, err := listMigrationFiles()
	if err != nil {
		return nil, err
	}

	var newlyApplied []string
	for _, name := range files {
		if _, ok := applied[name]; ok {
			continue
		}

		content, err := migrationFiles.ReadFile("migrations/" + name)
		if err != nil {
			return newlyApplied, fmt.Errorf("read migration %s: %w", name, err)
		}

		tx, err := conn.BeginTx(ctx, nil)
		if err != nil {
			return newlyApplied, fmt.Errorf("begin migration tx %s: %w", name, err)
		}

		if _, err := tx.ExecContext(ctx, string(content)); err != nil {
			_ = tx.Rollback()
			return newlyApplied, fmt.Errorf("execute migration %s: %w", name, err)
		}

		if _, err := tx.ExecContext(ctx, "INSERT INTO schema_migrations (version) VALUES ($1)", name); err != nil {
			_ = tx.Rollback()
			return newlyApplied, fmt.Errorf("record migration %s: %w", name, err)
		}

		if err := tx.Commit(); err != nil {
			return newlyApplied, fmt.Errorf("commit migration %s: %w", name, err)
		}

		newlyApplied = append(newlyApplied, name)
	}

	return newlyApplied, nil
}

// MigrateStatus returns every embedded migration filename with its applied status and timestamp.
func MigrateStatus(ctx context.Context, db *gorm.DB) ([]MigrationStatus, error) {
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("postgres underlying db: %w", err)
	}

	if err := EnsureMigrationsTable(ctx, sqlDB); err != nil {
		return nil, err
	}

	applied, err := loadAppliedMigrations(ctx, sqlDB)
	if err != nil {
		return nil, err
	}

	files, err := listMigrationFiles()
	if err != nil {
		return nil, err
	}

	statuses := make([]MigrationStatus, 0, len(files))
	for _, name := range files {
		status := MigrationStatus{Version: name}
		if ts, ok := applied[name]; ok {
			t := ts
			status.Applied = true
			status.AppliedAt = &t
		}
		statuses = append(statuses, status)
	}

	return statuses, nil
}

func listMigrationFiles() ([]string, error) {
	entries, err := fs.ReadDir(migrationFiles, "migrations")
	if err != nil {
		return nil, fmt.Errorf("read embedded migrations: %w", err)
	}

	files := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		files = append(files, entry.Name())
	}
	sort.Strings(files)
	return files, nil
}

func loadAppliedMigrations(ctx context.Context, db dbExecutor) (map[string]time.Time, error) {
	rows, err := db.QueryContext(ctx, "SELECT version, applied_at FROM schema_migrations")
	if err != nil {
		return nil, fmt.Errorf("query schema_migrations: %w", err)
	}
	defer rows.Close()

	applied := make(map[string]time.Time)
	for rows.Next() {
		var version string
		var appliedAt time.Time
		if err := rows.Scan(&version, &appliedAt); err != nil {
			return nil, fmt.Errorf("scan schema_migrations: %w", err)
		}
		applied[version] = appliedAt
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate schema_migrations: %w", err)
	}
	return applied, nil
}
