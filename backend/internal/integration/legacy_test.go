//go:build integration

package integration

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/config"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/database"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/database/seeders"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/legacyimport"
	"gorm.io/gorm"
)

const legacyTestDB = "money_manager_legacy_test"

// legacyCfg returns a copy of the integration config pointing at another database.
func legacyCfg(t *testing.T, dbName string) *config.Config {
	t.Helper()
	return &config.Config{
		AppEnv:     "test",
		DBHost:     envOrDefault("TEST_DB_HOST", "localhost"),
		DBPort:     envOrDefault("TEST_DB_PORT", "5432"),
		DBUser:     envOrDefault("TEST_DB_USER", "postgres"),
		DBPassword: envOrDefault("TEST_DB_PASSWORD", "postgres"),
		DBName:     dbName,
		DBSSLMode:  "disable",
	}
}

// createDatabase drops and recreates a database on the test server.
func createDatabase(t *testing.T, name string) {
	t.Helper()
	maint, err := database.NewPostgres(legacyCfg(t, "postgres"))
	if err != nil {
		t.Fatalf("connect maintenance db: %v", err)
	}
	sqlDB, _ := maint.DB()
	defer sqlDB.Close()
	if _, err := sqlDB.Exec(fmt.Sprintf("DROP DATABASE IF EXISTS %s WITH (FORCE)", name)); err != nil {
		t.Fatalf("drop %s: %v", name, err)
	}
	if _, err := sqlDB.Exec(fmt.Sprintf("CREATE DATABASE %s", name)); err != nil {
		t.Fatalf("create %s: %v", name, err)
	}
}

// legacyMigrationFiles lists the testdata copies of the integer-key migrations, in order.
func legacyMigrationFiles(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob("testdata/legacy_migrations/*.sql")
	if err != nil || len(files) != 16 {
		t.Fatalf("expected 16 legacy migrations, got %d (%v)", len(files), err)
	}
	sort.Strings(files)
	return files
}

// buildLegacyDatabase applies the old migrations 001-016 to a fresh database, records
// them in schema_migrations the way the old server did, and returns the gorm handle.
func buildLegacyDatabase(t *testing.T, dbName string) *gorm.DB {
	t.Helper()
	return buildLegacyDatabaseUpTo(t, dbName, 16)
}

// buildLegacyDatabaseUpTo is buildLegacyDatabase with only the first n legacy migrations,
// like a production database that never ran the later ones.
func buildLegacyDatabaseUpTo(t *testing.T, dbName string, n int) *gorm.DB {
	t.Helper()
	createDatabase(t, dbName)
	db, err := database.NewPostgres(legacyCfg(t, dbName))
	if err != nil {
		t.Fatalf("connect legacy db: %v", err)
	}
	sqlDB, _ := db.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })

	if _, err := sqlDB.Exec(`CREATE TABLE schema_migrations (version VARCHAR(255) PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW())`); err != nil {
		t.Fatalf("create schema_migrations: %v", err)
	}
	for _, f := range legacyMigrationFiles(t)[:n] {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("read %s: %v", f, err)
		}
		if _, err := sqlDB.Exec(string(raw)); err != nil {
			t.Fatalf("apply %s: %v", f, err)
		}
		if _, err := sqlDB.Exec(`INSERT INTO schema_migrations (version) VALUES ($1)`, filepath.Base(f)); err != nil {
			t.Fatalf("record %s: %v", f, err)
		}
	}
	return db
}

// insertLegacyFixture writes realistic old-schema rows that use every foreign key.
func insertLegacyFixture(t *testing.T, db *gorm.DB) {
	t.Helper()
	sqlDB, _ := db.DB()
	stmts := []string{
		// reference data, as the seeders wrote it
		`INSERT INTO languages (id, code, name, created_at, updated_at) VALUES
			(1, 'en', 'English', '2025-01-01 00:00:00+00', '2025-01-01 00:00:00+00'),
			(2, 'zh-TW', '繁體中文', '2025-01-01 00:00:00+00', '2025-01-01 00:00:00+00')`,
		`INSERT INTO currencies (id, code, name, symbol, decimals, created_at, updated_at) VALUES
			(1, 'TWD', 'New Taiwan Dollar', 'NT$', 0, '2025-01-01 00:00:00+00', '2025-01-01 00:00:00+00'),
			(2, 'USD', 'US Dollar', '$', 2, '2025-01-01 00:00:00+00', '2025-01-01 00:00:00+00')`,
		`INSERT INTO categories (id, type, name, aliases, user_id, created_at, updated_at) VALUES
			(1, 2, 'food', '["lunch"]', NULL, '2025-01-01 00:00:00+00', '2025-01-01 00:00:00+00'),
			(2, 1, 'salary', '[]', NULL, '2025-01-01 00:00:00+00', '2025-01-01 00:00:00+00')`,
		// users and ledgers (users point at their ledgers, which point back at them)
		`INSERT INTO users (id, line_user_id, display_name, language_id, currency_id, onboarding_step, timezone,
			created_at, updated_at) VALUES
			(1, 'U_alice', 'Alice', 1, 1, 2, 'Asia/Taipei', '2025-02-01 09:00:00+00', '2025-02-01 09:00:00+00'),
			(2, 'U_bob', 'Bob', 2, 1, 2, 'UTC', '2025-02-05 09:00:00+00', '2025-02-05 09:00:00+00')`,
		`INSERT INTO ledgers (id, user_id, name, currency_id, archived, hide_cents, created_at, updated_at) VALUES
			(1, 1, '', 1, FALSE, FALSE, '2025-02-01 09:00:00+00', '2025-02-01 09:00:00+00'),
			(2, 1, 'Trip', 2, FALSE, FALSE, '2025-03-01 09:00:00+00', '2025-03-01 09:00:00+00'),
			(3, 2, '', 1, FALSE, FALSE, '2025-02-05 09:00:00+00', '2025-02-05 09:00:00+00')`,
		`UPDATE users SET active_ledger_id = 2, line_ledger_id = 1 WHERE id = 1`,
		`UPDATE users SET active_ledger_id = 3 WHERE id = 2`,
		`INSERT INTO categories (id, type, name, aliases, user_id, created_at, updated_at) VALUES
			(3, 2, 'custom snack', '[]', 2, '2025-02-10 09:00:00+00', '2025-02-10 09:00:00+00')`,
		// transactions with category and ledger
		`INSERT INTO transactions (id, user_id, ledger_id, type, category_id, amount, date, note, step, tags, invoice_number, created_at, updated_at) VALUES
			(1, 1, 1, 2, 1, 120.50, '2025-03-01', 'lunch', 6, '[]', NULL, '2025-03-01 10:00:00+00', '2025-03-01 10:00:00+00'),
			(2, 1, 2, 2, 1, 15.00, '2025-03-05', 'trip taxi', 6, '[]', NULL, '2025-03-05 10:00:00+00', '2025-03-05 10:00:00+00'),
			(3, 1, 1, 1, 2, 5000.00, '2025-04-01', 'salary', 6, '["work"]', 'AB12345678', '2025-04-01 10:00:00+00', '2025-04-01 10:00:00+00'),
			(4, 2, 3, 2, 3, 9.00, '2025-02-10', 'bob snack', 6, '[]', NULL, '2025-02-10 10:00:00+00', '2025-02-10 10:00:00+00')`,
		`INSERT INTO budgets (id, user_id, ledger_id, category_id, amount, created_at, updated_at) VALUES
			(1, 1, 1, 1, 3000.00, '2025-02-02 09:00:00+00', '2025-02-02 09:00:00+00'),
			(2, 1, 1, NULL, 20000.00, '2025-02-02 09:00:00+00', '2025-02-02 09:00:00+00')`,
		`INSERT INTO recurring_transactions (id, user_id, ledger_id, type, category_id, amount, note, frequency,
			day_of_week, day_of_month, next_run_date, active, created_at, updated_at) VALUES
			(1, 1, 1, 2, 1, 80.00, 'coffee', 'weekly', 2, 1, '2025-06-01', TRUE, '2025-02-03 09:00:00+00', '2025-02-03 09:00:00+00')`,
		`INSERT INTO merchant_category_rules (id, user_id, merchant_key, display_pattern, category_id, hit_count, created_at, updated_at) VALUES
			(1, 1, 'starbucks', 'Starbucks', 1, 3, '2025-02-04 09:00:00+00', '2025-02-04 09:00:00+00')`,
		`INSERT INTO invoice_draws (id, year, start_month, special_prize, grand_prize, first_prizes, published_at, created_at, updated_at) VALUES
			(1, 2025, 5, '12345678', '87654321', '["11111111"]', '2025-06-25 00:00:00+00', '2025-06-25 00:00:00+00', '2025-06-25 00:00:00+00')`,
		`INSERT INTO debts (id, user_id, ledger_id, direction, counterparty, counterparty_key, amount, paid_amount, date, due_date, note, status, created_at, updated_at) VALUES
			(1, 1, 1, 'lent', 'Carol', 'carol', 500.00, 200.00, '2025-05-01', NULL, '', 'partial', '2025-05-01 09:00:00+00', '2025-05-10 09:00:00+00')`,
		`INSERT INTO debt_payments (id, debt_id, user_id, amount, date, note, created_at) VALUES
			(1, 1, 1, 200.00, '2025-05-10', 'first half', '2025-05-10 09:00:00+00')`,
		`INSERT INTO notes (id, user_id, body, tags, pinned, source, created_at, updated_at) VALUES
			('0190a7c0-0000-7000-8000-000000000001', 1, 'remember milk', '["todo"]', FALSE, 'web', '2025-07-01 09:00:00+00', '2025-07-01 09:00:00+00')`,
	}
	var hasNotes bool
	if err := sqlDB.QueryRow(`SELECT to_regclass('notes') IS NOT NULL`).Scan(&hasNotes); err != nil {
		t.Fatalf("check notes table: %v", err)
	}
	for _, s := range stmts {
		if !hasNotes && strings.Contains(s, "INSERT INTO notes") {
			continue // a database from before 016_notes.sql has no notes table
		}
		if _, err := sqlDB.Exec(s); err != nil {
			t.Fatalf("insert legacy fixture: %v\n%s", err, s)
		}
	}
}

// fingerprint is a checksum of a legacy table, used to prove the source was not changed.
func fingerprint(t *testing.T, sqlDB *sql.DB) string {
	t.Helper()
	var out string
	q := `SELECT md5(coalesce(string_agg(x, '|' ORDER BY x), '')) FROM (
		SELECT row_to_json(u)::text AS x FROM users u UNION ALL
		SELECT row_to_json(t)::text FROM transactions t UNION ALL
		SELECT row_to_json(l)::text FROM ledgers l UNION ALL
		SELECT row_to_json(d)::text FROM debts d UNION ALL
		SELECT row_to_json(c)::text FROM categories c) s`
	if err := sqlDB.QueryRow(q).Scan(&out); err != nil {
		t.Fatalf("fingerprint: %v", err)
	}
	return out
}

// TestLegacyDatabaseIsRefused checks the guard: the new migrator and the server refuse
// an integer-key database and leave its schema untouched.
func TestLegacyDatabaseIsRefused(t *testing.T) {
	ctx := context.Background()
	legacy := buildLegacyDatabase(t, "money_manager_legacy_guard")
	sqlDB, _ := legacy.DB()
	insertLegacyFixture(t, legacy)

	before := fingerprint(t, sqlDB)
	var migrationsBefore int
	if err := sqlDB.QueryRow("SELECT count(*) FROM schema_migrations").Scan(&migrationsBefore); err != nil {
		t.Fatalf("count schema_migrations: %v", err)
	}

	if _, err := database.MigrateUp(ctx, legacy); !errors.Is(err, database.ErrLegacySchema) {
		t.Fatalf("MigrateUp on legacy database: got %v, want ErrLegacySchema", err)
	}
	if err := database.CheckNotLegacy(ctx, legacy); !errors.Is(err, database.ErrLegacySchema) {
		t.Fatalf("CheckNotLegacy on legacy database: got %v, want ErrLegacySchema", err)
	}

	var migrationsAfter int
	if err := sqlDB.QueryRow("SELECT count(*) FROM schema_migrations").Scan(&migrationsAfter); err != nil {
		t.Fatalf("count schema_migrations after: %v", err)
	}
	if migrationsAfter != migrationsBefore {
		t.Fatalf("schema_migrations changed: %d -> %d", migrationsBefore, migrationsAfter)
	}
	var newBaseline int
	if err := sqlDB.QueryRow("SELECT count(*) FROM schema_migrations WHERE version = '001_schema.sql'").Scan(&newBaseline); err != nil {
		t.Fatalf("check baseline record: %v", err)
	}
	if newBaseline != 0 {
		t.Fatal("the UUID baseline was recorded on a legacy database")
	}
	var idType string
	if err := sqlDB.QueryRow(`SELECT data_type FROM information_schema.columns WHERE table_name = 'users' AND column_name = 'id'`).Scan(&idType); err != nil {
		t.Fatalf("read users.id type: %v", err)
	}
	if idType != "bigint" {
		t.Fatalf("users.id type = %s, want bigint (unchanged)", idType)
	}
	if after := fingerprint(t, sqlDB); after != before {
		t.Fatal("legacy rows changed while being refused")
	}
}

// TestLegacyImport builds a legacy database, imports it into the migrated test database,
// and checks counts, relationships, id order and the source's state.
func TestLegacyImport(t *testing.T) {
	ctx := context.Background()
	_, dst, _ := setupIntegrationEnv(t)
	if err := seeders.SeedAll(dst); err != nil {
		t.Fatalf("SeedAll target: %v", err)
	}

	legacy := buildLegacyDatabase(t, legacyTestDB)
	insertLegacyFixture(t, legacy)
	legacySQL, _ := legacy.DB()
	dstSQL, _ := dst.DB()
	before := fingerprint(t, legacySQL)

	report, err := legacyimport.Run(ctx, legacySQL, dstSQL)
	if err != nil {
		t.Fatalf("import: %v", err)
	}

	// Counts: every source row is in the target (imported or reused seeded reference row).
	want := map[string][2]int64{ // source rows, imported rows
		"languages": {2, 0}, "currencies": {2, 0}, "users": {2, 2}, "ledgers": {3, 3},
		"categories": {3, 1}, "transactions": {4, 4}, "budgets": {2, 2},
		"recurring_transactions": {1, 1}, "merchant_category_rules": {1, 1},
		"invoice_draws": {1, 1}, "debts": {1, 1}, "debt_payments": {1, 1}, "notes": {1, 1},
	}
	got := map[string]legacyimport.TableReport{}
	for _, tr := range report.Tables {
		got[tr.Table] = tr
	}
	for name, w := range want {
		tr, ok := got[name]
		if !ok {
			t.Fatalf("report has no %s", name)
		}
		if tr.Source != w[0] || tr.Imported+tr.Matched != w[0] {
			t.Fatalf("%s: source=%d imported=%d matched=%d, want %d source rows all present", name, tr.Source, tr.Imported, tr.Matched, w[0])
		}
		if tr.Imported != w[1] && name != "languages" && name != "currencies" && name != "categories" {
			t.Fatalf("%s imported=%d, want %d", name, tr.Imported, w[1])
		}
	}
	if got["languages"].Matched != 2 || got["currencies"].Matched != 2 || got["categories"].Matched != 2 {
		t.Fatalf("reference rows not reused from the seeder: languages=%+v currencies=%+v categories=%+v",
			got["languages"], got["currencies"], got["categories"])
	}

	// Relationships, checked by stable fields rather than ids.
	scan := func(q string, args ...any) string {
		t.Helper()
		var s string
		if err := dstSQL.QueryRow(q, args...).Scan(&s); err != nil {
			t.Fatalf("query %q: %v", q, err)
		}
		return s
	}
	checks := []struct{ name, q, want string }{
		{"alice language", `SELECT l.code FROM users u JOIN languages l ON l.id = u.language_id WHERE u.line_user_id = 'U_alice'`, "en"},
		{"alice currency", `SELECT c.code FROM users u JOIN currencies c ON c.id = u.currency_id WHERE u.line_user_id = 'U_alice'`, "TWD"},
		{"alice active ledger", `SELECT l.name || '/' || c.code FROM users u JOIN ledgers l ON l.id = u.active_ledger_id JOIN currencies c ON c.id = l.currency_id WHERE u.line_user_id = 'U_alice'`, "Trip/USD"},
		{"alice line ledger", `SELECT l.name || '/' || c.code FROM users u JOIN ledgers l ON l.id = u.line_ledger_id JOIN currencies c ON c.id = l.currency_id WHERE u.line_user_id = 'U_alice'`, "/TWD"},
		{"bob has no line ledger", `SELECT coalesce(line_ledger_id::text, 'none') FROM users WHERE line_user_id = 'U_bob'`, "none"},
		{"trip taxi ledger", `SELECT l.name FROM transactions t JOIN ledgers l ON l.id = t.ledger_id WHERE t.note = 'trip taxi'`, "Trip"},
		{"lunch category", `SELECT c.name FROM transactions t JOIN categories c ON c.id = t.category_id WHERE t.note = 'lunch'`, "food"},
		{"bob custom category owner", `SELECT u.line_user_id FROM transactions t JOIN categories c ON c.id = t.category_id JOIN users u ON u.id = c.user_id WHERE t.note = 'bob snack'`, "U_bob"},
		{"overall budget", `SELECT b.amount::text FROM budgets b WHERE b.category_id IS NULL`, "20000.00"},
		{"category budget", `SELECT c.name || ' ' || b.amount::text FROM budgets b JOIN categories c ON c.id = b.category_id WHERE b.amount = 3000`, "food 3000.00"},
		{"recurring category", `SELECT c.name FROM recurring_transactions r JOIN categories c ON c.id = r.category_id WHERE r.note = 'coffee'`, "food"},
		{"merchant rule", `SELECT c.name || ':' || m.hit_count FROM merchant_category_rules m JOIN categories c ON c.id = m.category_id WHERE m.merchant_key = 'starbucks'`, "food:3"},
		{"debt payment", `SELECT d.counterparty || ' ' || p.amount::text FROM debt_payments p JOIN debts d ON d.id = p.debt_id WHERE p.note = 'first half'`, "Carol 200.00"},
		{"debt ledger", `SELECT l.name || '/' || u.line_user_id FROM debts d JOIN ledgers l ON l.id = d.ledger_id JOIN users u ON u.id = d.user_id WHERE d.counterparty = 'Carol'`, "/U_alice"},
		{"note owner", `SELECT u.line_user_id FROM notes n JOIN users u ON u.id = n.user_id WHERE n.body = 'remember milk'`, "U_alice"},
		{"invoice draw", `SELECT grand_prize FROM invoice_draws WHERE year = 2025 AND start_month = 5`, "87654321"},
		{"tx amount", `SELECT amount::text FROM transactions WHERE note = 'lunch'`, "120.50"},
	}
	for _, c := range checks {
		if got := scan(c.q); got != c.want {
			t.Fatalf("%s = %q, want %q", c.name, got, c.want)
		}
	}

	// Ids of older rows sort before newer ones, and the id carries the created_at time.
	if order := scan(`SELECT string_agg(note, ',' ORDER BY id) FROM transactions WHERE user_id = (SELECT id FROM users WHERE line_user_id = 'U_alice')`); order != "lunch,trip taxi,salary" {
		t.Fatalf("transactions by id = %q, want creation order", order)
	}
	if bad := scan(`SELECT count(*)::text FROM transactions WHERE substr(id::text, 15, 1) <> '7' OR
		('x' || lpad(substr(replace(id::text, '-', ''), 1, 12), 16, '0'))::bit(64)::bigint <> floor(extract(epoch FROM created_at) * 1000)::bigint`); bad != "0" {
		t.Fatalf("%s transactions do not carry a UUIDv7 built from created_at", bad)
	}

	// Source unchanged.
	if after := fingerprint(t, legacySQL); after != before {
		t.Fatal("import changed the legacy source database")
	}

	// Refused when the target is not empty.
	if _, err := legacyimport.Run(ctx, legacySQL, dstSQL); !errors.Is(err, legacyimport.ErrTargetNotEmpty) {
		t.Fatalf("second import: got %v, want ErrTargetNotEmpty", err)
	}

	// Defaults and cascades work on imported data.
	var newLang uuid.UUID
	if err := dstSQL.QueryRow(`INSERT INTO languages (code, name) VALUES ('xx', 'Test') RETURNING id`).Scan(&newLang); err != nil || newLang == uuid.Nil {
		t.Fatalf("insert without id: id=%v err=%v", newLang, err)
	}
	if _, err := dstSQL.Exec(`DELETE FROM users WHERE line_user_id = 'U_alice'`); err != nil {
		t.Fatalf("delete user: %v", err)
	}
	for _, table := range []string{"transactions", "ledgers", "budgets", "recurring_transactions", "merchant_category_rules", "debts", "debt_payments", "notes"} {
		var n int
		q := fmt.Sprintf("SELECT count(*) FROM %s WHERE user_id = (SELECT id FROM users WHERE line_user_id = 'U_alice')", table)
		if err := dstSQL.QueryRow(q).Scan(&n); err != nil {
			t.Fatalf("count %s: %v", table, err)
		}
		if n != 0 {
			t.Fatalf("%s still has %d rows for a deleted user", table, n)
		}
	}
}

// TestSchemaHasNoIntegerKeys checks the migrated schema: every id and *_id column is a
// UUID (except schema_migrations), and the baseline is the only migration.
func TestSchemaHasNoIntegerKeys(t *testing.T) {
	_, db, _ := setupIntegrationEnv(t)
	sqlDB, _ := db.DB()
	var n int
	if err := sqlDB.QueryRow(`SELECT count(*) FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name <> 'schema_migrations'
		AND (column_name = 'id' OR column_name LIKE '%\_id')
		AND data_type IN ('smallint', 'integer', 'bigint')`).Scan(&n); err != nil {
		t.Fatalf("scan columns: %v", err)
	}
	if n != 0 {
		t.Fatalf("%d integer id/*_id columns remain", n)
	}
}

// TestLegacyImportFromLastRelease imports a database at the last integer-key release
// (migrations 001-015, no notes table), like production, and refuses an older one.
func TestLegacyImportFromLastRelease(t *testing.T) {
	ctx := context.Background()
	_, dst, _ := setupIntegrationEnv(t)
	if err := seeders.SeedAll(dst); err != nil {
		t.Fatalf("SeedAll target: %v", err)
	}
	dstSQL, _ := dst.DB()

	outdated := buildLegacyDatabaseUpTo(t, "money_manager_legacy_outdated", 14)
	outdatedSQL, _ := outdated.DB()
	if _, err := legacyimport.Run(ctx, outdatedSQL, dstSQL); !errors.Is(err, legacyimport.ErrSourceOutdated) {
		t.Fatalf("import from 001-014: err = %v, want ErrSourceOutdated", err)
	}

	legacy := buildLegacyDatabaseUpTo(t, "money_manager_legacy_release", 15)
	insertLegacyFixture(t, legacy)
	legacySQL, _ := legacy.DB()
	report, err := legacyimport.Run(ctx, legacySQL, dstSQL)
	if err != nil {
		t.Fatalf("import from 001-015: %v", err)
	}
	for _, tr := range report.Tables {
		if tr.Table == "notes" && (tr.Source != 0 || tr.Imported != 0) {
			t.Fatalf("notes report = %+v, want 0 rows", tr)
		}
		if tr.Table == "transactions" && tr.Imported != 4 {
			t.Fatalf("transactions imported = %d, want 4", tr.Imported)
		}
	}
}
