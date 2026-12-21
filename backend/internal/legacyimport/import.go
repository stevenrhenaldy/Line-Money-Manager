// Package legacyimport copies a database that uses the old integer keys into a new
// database that already has the UUID schema applied (migration 001_schema.sql).
//
// The source is only read, inside a read-only transaction. The target is written in a
// single transaction that commits only after every table's row counts match.
package legacyimport

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/idgen"
)

// ErrTargetNotEmpty is returned when the target already holds users or transactions.
// Importing into it could duplicate or mix data, so the import refuses to start.
var ErrTargetNotEmpty = errors.New("target database is not empty: it already has users or transactions; import needs a freshly migrated database")

// ErrSourceOutdated is returned when the source database has not applied every migration
// of the last integer-key release. Run that release (v2.2.0) against it once so it
// migrates, then import.
var ErrSourceOutdated = errors.New("source database is behind the last integer-key release; run v2.2.0 against it once so it migrates, then retry")

// requiredSourceMigrations are the migrations of the last integer-key release (v2.2.0).
// 016_notes.sql was never released with integer keys, so the notes table is optional.
var requiredSourceMigrations = []string{
	"001_init.sql",
	"002_timezone_numeric_currencies.sql",
	"003_user_custom_categories.sql",
	"004_transaction_invoice_number.sql",
	"005_budgets_recurring_invoices.sql",
	"006_invoice_draws.sql",
	"007_transaction_tags.sql",
	"008_user_carrier_code.sql",
	"009_merchant_category_rules.sql",
	"010_debts_iou_ledger.sql",
	"011_ledgers.sql",
	"012_line_ledger.sql",
	"013_whole_unit_currencies.sql",
	"014_ledger_hide_cents.sql",
	"015_user_chat_menu.sql",
}

// TableReport is the per-table result of an import.
type TableReport struct {
	Table    string
	Source   int64 // rows in the source table
	Imported int64 // rows inserted into the target
	Matched  int64 // reference rows (languages, currencies, global categories) that already existed in the target and were reused
}

// Report lists every table in import order.
type Report struct {
	Tables []TableReport
}

// fk is a column holding an old integer id, and the table it points to.
type fk struct {
	col string
	ref string
}

// table describes how one legacy table is copied.
type table struct {
	name string
	fks  []fk
	// cols are copied unchanged. created_at is used to build the new UUIDv7 id.
	cols []string
	// deferred foreign keys are set after the referenced table is imported (users <-> ledgers).
	deferred []fk
	// reference tables are matched to rows the target already has (seeded data) instead of
	// being inserted twice. key returns the match query and args for a source row.
	reference bool
	key       func(vals map[string]any) (string, []any, bool)
	// keepID is set when the id is already a UUID in the source (notes).
	keepID bool
	// optional tables may be missing from the source; they are then skipped with 0 rows.
	optional bool
}

var tables = []table{
	{name: "languages", reference: true, cols: []string{"code", "name", "created_at", "updated_at"},
		key: func(v map[string]any) (string, []any, bool) {
			return "SELECT id FROM languages WHERE code = $1", []any{v["code"]}, true
		}},
	{name: "currencies", reference: true, cols: []string{"code", "name", "symbol", "decimals", "created_at", "updated_at"},
		key: func(v map[string]any) (string, []any, bool) {
			return "SELECT id FROM currencies WHERE code = $1", []any{v["code"]}, true
		}},
	{name: "users",
		fks:      []fk{{"language_id", "languages"}, {"currency_id", "currencies"}},
		deferred: []fk{{"active_ledger_id", "ledgers"}, {"line_ledger_id", "ledgers"}},
		cols: []string{"line_user_id", "display_name", "picture_url", "onboarding_step", "timezone",
			"carrier_code", "chat_menu_theme", "chat_menu_app_theme", "rich_menu_id", "created_at", "updated_at"}},
	{name: "ledgers",
		fks:  []fk{{"user_id", "users"}, {"currency_id", "currencies"}},
		cols: []string{"name", "archived", "hide_cents", "created_at", "updated_at"}},
	{name: "categories",
		fks:       []fk{{"user_id", "users"}},
		cols:      []string{"type", "name", "aliases", "created_at", "updated_at"},
		reference: true,
		// Only the shared (global) categories have no user; those are matched by type and name.
		key: func(v map[string]any) (string, []any, bool) {
			if v["user_id"] != nil {
				return "", nil, false
			}
			return "SELECT id FROM categories WHERE user_id IS NULL AND type = $1 AND name = $2", []any{v["type"], v["name"]}, true
		}},
	{name: "transactions",
		fks:  []fk{{"user_id", "users"}, {"ledger_id", "ledgers"}, {"category_id", "categories"}},
		cols: []string{"type", "amount", "date", "note", "step", "tags", "invoice_number", "created_at", "updated_at"}},
	{name: "budgets",
		fks:  []fk{{"user_id", "users"}, {"ledger_id", "ledgers"}, {"category_id", "categories"}},
		cols: []string{"amount", "created_at", "updated_at"}},
	{name: "recurring_transactions",
		fks: []fk{{"user_id", "users"}, {"ledger_id", "ledgers"}, {"category_id", "categories"}},
		cols: []string{"type", "amount", "note", "frequency", "day_of_week", "day_of_month", "next_run_date",
			"active", "created_at", "updated_at"}},
	{name: "merchant_category_rules",
		fks:  []fk{{"user_id", "users"}, {"category_id", "categories"}},
		cols: []string{"merchant_key", "display_pattern", "hit_count", "created_at", "updated_at"}},
	{name: "invoice_draws",
		cols: []string{"year", "start_month", "special_prize", "grand_prize", "first_prizes", "published_at", "created_at", "updated_at"}},
	{name: "debts",
		fks: []fk{{"user_id", "users"}, {"ledger_id", "ledgers"}},
		cols: []string{"direction", "counterparty", "counterparty_key", "amount", "paid_amount", "date",
			"due_date", "note", "status", "created_at", "updated_at"}},
	{name: "debt_payments",
		fks:  []fk{{"debt_id", "debts"}, {"user_id", "users"}},
		cols: []string{"amount", "date", "note", "created_at"}},
	{name: "notes", keepID: true, optional: true,
		fks:  []fk{{"user_id", "users"}},
		cols: []string{"body", "tags", "pinned", "archived_at", "deleted_at", "source", "created_at", "updated_at"}},
}

// numericCols are read as text so no precision is lost on the way across.
var numericCols = map[string]bool{"amount": true, "paid_amount": true}

// Run copies every table from src into dst. dst must be migrated and empty. It returns
// the per-table counts; on any error nothing is written to dst.
func Run(ctx context.Context, src, dst *sql.DB) (Report, error) {
	var report Report

	var srcIDType string
	if err := src.QueryRowContext(ctx,
		`SELECT data_type FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = 'users' AND column_name = 'id'`,
	).Scan(&srcIDType); err != nil || (srcIDType != "bigint" && srcIDType != "integer") {
		return report, errors.New("source is not a legacy integer-ID database (users.id is not an integer column)")
	}

	if err := checkSourceMigrations(ctx, src); err != nil {
		return report, err
	}

	dtx, err := dst.BeginTx(ctx, nil)
	if err != nil {
		return report, fmt.Errorf("begin target transaction: %w", err)
	}
	defer func() { _ = dtx.Rollback() }()

	var n int64
	for _, q := range []string{"SELECT count(*) FROM users", "SELECT count(*) FROM transactions"} {
		if err := dtx.QueryRowContext(ctx, q).Scan(&n); err != nil {
			return report, fmt.Errorf("check target: %w", err)
		}
		if n > 0 {
			return report, ErrTargetNotEmpty
		}
	}

	stx, err := src.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return report, fmt.Errorf("begin source transaction: %w", err)
	}
	defer func() { _ = stx.Rollback() }()

	im := &importer{src: stx, dst: dtx, ids: map[string]map[int64]uuid.UUID{}}
	var pending []pendingUser
	for _, t := range tables {
		tr, err := im.copyTable(ctx, t, &pending)
		if err != nil {
			return report, fmt.Errorf("import %s: %w", t.name, err)
		}
		report.Tables = append(report.Tables, tr)
	}

	if err := dtx.Commit(); err != nil {
		return report, fmt.Errorf("commit target: %w", err)
	}
	return report, nil
}

// checkSourceMigrations makes sure the source has every column the import reads.
func checkSourceMigrations(ctx context.Context, src *sql.DB) error {
	rows, err := src.QueryContext(ctx, "SELECT version FROM schema_migrations")
	if err != nil {
		return fmt.Errorf("read source schema_migrations: %w", err)
	}
	defer rows.Close()
	applied := map[string]bool{}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return fmt.Errorf("read source schema_migrations: %w", err)
		}
		applied[v] = true
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read source schema_migrations: %w", err)
	}
	var missing []string
	for _, name := range requiredSourceMigrations {
		if !applied[name] {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("%w (missing %s)", ErrSourceOutdated, strings.Join(missing, ", "))
	}
	return nil
}

type pendingUser struct {
	id     uuid.UUID
	active sql.NullInt64
	line   sql.NullInt64
}

type importer struct {
	src *sql.Tx
	dst *sql.Tx
	ids map[string]map[int64]uuid.UUID
}

func (im *importer) copyTable(ctx context.Context, t table, pending *[]pendingUser) (TableReport, error) {
	tr := TableReport{Table: t.name}
	if t.optional {
		var exists bool
		if err := im.src.QueryRowContext(ctx, "SELECT to_regclass($1) IS NOT NULL", t.name).Scan(&exists); err != nil {
			return tr, fmt.Errorf("check source table: %w", err)
		}
		if !exists {
			return tr, nil
		}
	}
	if err := im.src.QueryRowContext(ctx, "SELECT count(*) FROM "+t.name).Scan(&tr.Source); err != nil {
		return tr, fmt.Errorf("count source: %w", err)
	}
	im.ids[t.name] = map[int64]uuid.UUID{}

	idExpr := "id"
	if t.keepID {
		idExpr = "id::text"
	}
	var selectCols []string
	selectCols = append(selectCols, idExpr)
	for _, f := range t.fks {
		selectCols = append(selectCols, f.col)
	}
	for _, f := range t.deferred {
		selectCols = append(selectCols, f.col)
	}
	for _, c := range t.cols {
		if numericCols[c] {
			c = c + "::text AS " + c
		}
		selectCols = append(selectCols, c)
	}
	rows, err := im.src.QueryContext(ctx, "SELECT "+strings.Join(selectCols, ", ")+" FROM "+t.name+" ORDER BY id")
	if err != nil {
		return tr, fmt.Errorf("read source: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			oldID   any
			fkVals  = make([]sql.NullInt64, len(t.fks))
			defVals = make([]sql.NullInt64, len(t.deferred))
			colVals = make([]any, len(t.cols))
			dests   []any
		)
		dests = append(dests, &oldID)
		for i := range fkVals {
			dests = append(dests, &fkVals[i])
		}
		for i := range defVals {
			dests = append(dests, &defVals[i])
		}
		for i := range colVals {
			dests = append(dests, &colVals[i])
		}
		if err := rows.Scan(dests...); err != nil {
			return tr, fmt.Errorf("scan source: %w", err)
		}

		vals := make(map[string]any, len(t.cols)+len(t.fks))
		for i, c := range t.cols {
			v := colVals[i]
			if b, ok := v.([]byte); ok {
				v = string(b)
			}
			vals[c] = v
		}
		// Reference matching: the source value of a foreign key is needed by key().
		for i, f := range t.fks {
			if fkVals[i].Valid {
				vals[f.col] = fkVals[i].Int64
			} else {
				vals[f.col] = nil
			}
		}

		var newID uuid.UUID
		if t.keepID {
			newID, err = uuid.Parse(oldID.(string))
			if err != nil {
				return tr, fmt.Errorf("parse uuid: %w", err)
			}
		} else {
			oldInt, err := toInt64(oldID)
			if err != nil {
				return tr, err
			}
			created, _ := vals["created_at"].(time.Time)
			if created.IsZero() {
				created = time.Now()
			}
			newID = idgen.NewAt(created)
			im.ids[t.name][oldInt] = newID
		}

		if t.reference {
			if query, args, ok := t.key(vals); ok {
				var existing uuid.UUID
				err := im.dst.QueryRowContext(ctx, query, args...).Scan(&existing)
				if err == nil {
					// Reuse the seeded row, and make it match the source.
					if err := im.updateReference(ctx, t, existing, vals); err != nil {
						return tr, err
					}
					im.ids[t.name][oldIDInt(oldID)] = existing
					tr.Matched++
					continue
				}
				if !errors.Is(err, sql.ErrNoRows) {
					return tr, fmt.Errorf("match reference row: %w", err)
				}
			}
		}

		cols := []string{"id"}
		args := []any{newID}
		for _, c := range t.cols {
			cols = append(cols, c)
			args = append(args, vals[c])
		}
		for i, f := range t.fks {
			ref, err := im.mapID(f.ref, fkVals[i], f.col)
			if err != nil {
				return tr, err
			}
			cols = append(cols, f.col)
			args = append(args, ref)
		}
		if t.name == "users" {
			// Users reference ledgers that do not exist yet; set them after the ledgers.
			*pending = append(*pending, pendingUser{id: newID, active: defVals[0], line: defVals[1]})
		}
		if err := im.insert(ctx, t.name, cols, args); err != nil {
			return tr, err
		}
		tr.Imported++
	}
	if err := rows.Err(); err != nil {
		return tr, fmt.Errorf("iterate source: %w", err)
	}

	if t.name == "ledgers" {
		for _, p := range *pending {
			if err := im.setUserLedgers(ctx, p); err != nil {
				return tr, err
			}
		}
		*pending = nil
	}

	mapped := int64(len(im.ids[t.name]))
	if t.keepID {
		mapped = tr.Imported + tr.Matched
	}
	if mapped != tr.Source {
		return tr, fmt.Errorf("%s: %d source rows but %d mapped", t.name, tr.Source, mapped)
	}
	if !t.reference {
		var count int64
		if err := im.dst.QueryRowContext(ctx, "SELECT count(*) FROM "+t.name).Scan(&count); err != nil {
			return tr, fmt.Errorf("count target: %w", err)
		}
		if count != tr.Source {
			return tr, fmt.Errorf("%s: %d source rows but %d target rows", t.name, tr.Source, count)
		}
	}
	return tr, nil
}

// oldIDInt reads the id scanned as any; it is only called for integer-keyed tables.
func oldIDInt(v any) int64 {
	n, _ := toInt64(v)
	return n
}

func toInt64(v any) (int64, error) {
	switch n := v.(type) {
	case int64:
		return n, nil
	case int32:
		return int64(n), nil
	case int:
		return int64(n), nil
	}
	return 0, fmt.Errorf("unexpected id type %T", v)
}

// mapID returns the target id for an old integer foreign key, or nil when the source
// value is NULL. A dangling reference is an error: the source had foreign keys.
func (im *importer) mapID(ref string, v sql.NullInt64, col string) (any, error) {
	if !v.Valid {
		return nil, nil
	}
	id, ok := im.ids[ref][v.Int64]
	if !ok {
		return nil, fmt.Errorf("%s: references %s id %d which was not imported", col, ref, v.Int64)
	}
	return id, nil
}

func (im *importer) insert(ctx context.Context, table string, cols []string, args []any) error {
	placeholders := make([]string, len(args))
	for i := range args {
		placeholders[i] = fmt.Sprintf("$%d", i+1)
	}
	q := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)", table, strings.Join(cols, ", "), strings.Join(placeholders, ", "))
	if _, err := im.dst.ExecContext(ctx, q, args...); err != nil {
		return fmt.Errorf("insert %s: %w", table, err)
	}
	return nil
}

// updateReference makes a seeded reference row match the source row's values.
func (im *importer) updateReference(ctx context.Context, t table, id uuid.UUID, vals map[string]any) error {
	var sets []string
	args := []any{id}
	for _, c := range t.cols {
		if c == "created_at" || c == "updated_at" {
			continue
		}
		args = append(args, vals[c])
		sets = append(sets, fmt.Sprintf("%s = $%d", c, len(args)))
	}
	if len(sets) == 0 {
		return nil
	}
	q := fmt.Sprintf("UPDATE %s SET %s WHERE id = $1", t.name, strings.Join(sets, ", "))
	if _, err := im.dst.ExecContext(ctx, q, args...); err != nil {
		return fmt.Errorf("update reference %s: %w", t.name, err)
	}
	return nil
}

func (im *importer) setUserLedgers(ctx context.Context, p pendingUser) error {
	active, err := im.mapID("ledgers", p.active, "active_ledger_id")
	if err != nil {
		return err
	}
	line, err := im.mapID("ledgers", p.line, "line_ledger_id")
	if err != nil {
		return err
	}
	if _, err := im.dst.ExecContext(ctx,
		"UPDATE users SET active_ledger_id = $2, line_ledger_id = $3 WHERE id = $1",
		p.id, active, line); err != nil {
		return fmt.Errorf("set users ledgers: %w", err)
	}
	return nil
}
