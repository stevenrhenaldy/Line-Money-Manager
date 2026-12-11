-- 001_schema.sql
-- Baseline schema. Every primary and foreign key is a UUID (version 7 when the
-- application creates the row; gen_random_uuid() when inserted by hand).
-- Consolidates the earlier integer-key migrations into one fresh schema. Existing
-- databases with the old integer keys are migrated with `cli db:import-legacy`
-- (see docs/UUID_MIGRATION.md).


CREATE TABLE languages (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code VARCHAR(16) NOT NULL UNIQUE,
    name VARCHAR(64) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE currencies (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code VARCHAR(16) NOT NULL UNIQUE,
    name VARCHAR(64) NOT NULL,
    symbol VARCHAR(16) NOT NULL,
    decimals SMALLINT NOT NULL DEFAULT 2 CHECK (decimals IN (0, 2)),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    line_user_id VARCHAR(64) NOT NULL UNIQUE,
    display_name VARCHAR(128) NOT NULL DEFAULT '',
    picture_url TEXT NOT NULL DEFAULT '',
    language_id UUID REFERENCES languages (id) ON DELETE SET NULL,
    currency_id UUID REFERENCES currencies (id) ON DELETE SET NULL,
    onboarding_step SMALLINT NOT NULL DEFAULT 0,
    timezone VARCHAR(64) NOT NULL DEFAULT 'UTC',
    carrier_code VARCHAR(16) NOT NULL DEFAULT '',
    -- Foreign keys to ledgers are added after ledgers exist (users and ledgers reference each other).
    active_ledger_id UUID,
    line_ledger_id UUID,
    chat_menu_theme VARCHAR(8) NOT NULL DEFAULT 'auto',
    chat_menu_app_theme VARCHAR(8) NOT NULL DEFAULT '',
    rich_menu_id VARCHAR(64) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE ledgers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- Empty name means "show the currency code" (the default ledger is created unnamed).
    name VARCHAR(64) NOT NULL DEFAULT '',
    -- NULL only until a user who is still onboarding picks a currency.
    currency_id UUID REFERENCES currencies (id) ON DELETE SET NULL,
    archived BOOLEAN NOT NULL DEFAULT FALSE,
    hide_cents BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_ledgers_user ON ledgers (user_id, id);

ALTER TABLE users
    ADD CONSTRAINT users_active_ledger_id_fkey FOREIGN KEY (active_ledger_id) REFERENCES ledgers (id) ON DELETE SET NULL,
    ADD CONSTRAINT users_line_ledger_id_fkey FOREIGN KEY (line_ledger_id) REFERENCES ledgers (id) ON DELETE SET NULL;

CREATE TABLE categories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    -- NULL for the shared (global) categories; set for a user's custom category.
    user_id UUID REFERENCES users (id) ON DELETE CASCADE,
    type SMALLINT NOT NULL CHECK (type IN (1, 2)),
    name VARCHAR(64) NOT NULL,
    aliases JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_categories_type ON categories (type);
CREATE INDEX idx_categories_aliases ON categories USING GIN (aliases);
CREATE INDEX idx_categories_user_id ON categories (user_id);
CREATE UNIQUE INDEX uq_categories_global_type_name ON categories (type, name) WHERE user_id IS NULL;
CREATE UNIQUE INDEX uq_categories_user_type_name ON categories (user_id, type, name) WHERE user_id IS NOT NULL;

CREATE TABLE transactions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    ledger_id UUID NOT NULL REFERENCES ledgers (id) ON DELETE CASCADE,
    type SMALLINT NOT NULL CHECK (type IN (1, 2)),
    category_id UUID REFERENCES categories (id) ON DELETE SET NULL,
    amount NUMERIC(14,2) NOT NULL DEFAULT 0 CHECK (amount >= 0),
    date DATE,
    note TEXT NOT NULL DEFAULT '',
    step SMALLINT NOT NULL DEFAULT 0,
    tags JSONB NOT NULL DEFAULT '[]'::jsonb,
    invoice_number VARCHAR(16),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_transactions_user_date ON transactions (user_id, date DESC);
CREATE INDEX idx_transactions_user_step ON transactions (user_id, step);
CREATE INDEX idx_transactions_tags_gin ON transactions USING GIN (tags);
CREATE INDEX idx_transactions_user_invoice ON transactions (user_id, invoice_number) WHERE invoice_number IS NOT NULL;
CREATE INDEX idx_transactions_ledger_date ON transactions (ledger_id, date DESC);

CREATE TABLE budgets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    ledger_id UUID NOT NULL REFERENCES ledgers (id) ON DELETE CASCADE,
    category_id UUID REFERENCES categories (id) ON DELETE CASCADE,
    amount NUMERIC(14, 2) NOT NULL CHECK (amount > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX idx_budgets_ledger_overall ON budgets (ledger_id) WHERE category_id IS NULL;
CREATE UNIQUE INDEX idx_budgets_ledger_category ON budgets (ledger_id, category_id) WHERE category_id IS NOT NULL;

CREATE TABLE recurring_transactions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    ledger_id UUID NOT NULL REFERENCES ledgers (id) ON DELETE CASCADE,
    type SMALLINT NOT NULL CHECK (type IN (1, 2)),
    category_id UUID NOT NULL REFERENCES categories (id) ON DELETE RESTRICT,
    amount NUMERIC(14, 2) NOT NULL CHECK (amount > 0),
    note TEXT NOT NULL DEFAULT '',
    frequency VARCHAR(16) NOT NULL CHECK (frequency IN ('weekly', 'monthly')),
    day_of_week SMALLINT NOT NULL DEFAULT 0,
    day_of_month SMALLINT NOT NULL DEFAULT 1,
    next_run_date DATE NOT NULL,
    active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_recurring_active_next ON recurring_transactions (active, next_run_date);

CREATE TABLE invoice_draws (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    year INT NOT NULL,
    start_month SMALLINT NOT NULL CHECK (start_month IN (1, 3, 5, 7, 9, 11)),
    special_prize VARCHAR(8) NOT NULL DEFAULT '',
    grand_prize VARCHAR(8) NOT NULL DEFAULT '',
    first_prizes JSONB NOT NULL DEFAULT '[]'::jsonb,
    published_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (year, start_month)
);

CREATE TABLE merchant_category_rules (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    merchant_key VARCHAR(128) NOT NULL,
    display_pattern VARCHAR(128) NOT NULL,
    category_id UUID NOT NULL REFERENCES categories (id) ON DELETE CASCADE,
    hit_count INTEGER NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_merchant_rules_user_key UNIQUE (user_id, merchant_key)
);

CREATE INDEX idx_merchant_rules_user_id ON merchant_category_rules (user_id);

CREATE TABLE debts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    ledger_id UUID NOT NULL REFERENCES ledgers (id) ON DELETE CASCADE,
    direction VARCHAR(16) NOT NULL CHECK (direction IN ('lent', 'borrowed')),
    counterparty VARCHAR(128) NOT NULL,
    counterparty_key VARCHAR(128) NOT NULL,
    amount NUMERIC(14, 2) NOT NULL CHECK (amount > 0),
    paid_amount NUMERIC(14, 2) NOT NULL DEFAULT 0 CHECK (paid_amount >= 0),
    date DATE NOT NULL,
    due_date DATE,
    note TEXT NOT NULL DEFAULT '',
    status VARCHAR(16) NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'partial', 'settled')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_debts_user_status_date ON debts (user_id, status, date DESC);
CREATE INDEX idx_debts_user_counterparty ON debts (user_id, counterparty_key);
CREATE INDEX idx_debts_ledger_status_date ON debts (ledger_id, status, date DESC);

CREATE TABLE debt_payments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    debt_id UUID NOT NULL REFERENCES debts (id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    amount NUMERIC(14, 2) NOT NULL CHECK (amount > 0),
    date DATE NOT NULL,
    note TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_debt_payments_debt ON debt_payments (debt_id, date DESC);

-- Personal notes. Archive is archived_at; Trash is deleted_at (GORM soft delete).
-- Trashed notes are removed for good by the server's hourly cleanup after 7 days.
CREATE TABLE notes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    body TEXT NOT NULL CHECK (char_length(body) BETWEEN 1 AND 2000),
    tags JSONB NOT NULL DEFAULT '[]'::jsonb,
    pinned BOOLEAN NOT NULL DEFAULT FALSE,
    archived_at TIMESTAMPTZ NULL,
    deleted_at TIMESTAMPTZ NULL,
    source VARCHAR(8) NOT NULL DEFAULT 'web' CHECK (source IN ('chat', 'web')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_notes_user_deleted_archived ON notes (user_id, deleted_at, archived_at);
CREATE INDEX idx_notes_deleted_at ON notes (deleted_at) WHERE deleted_at IS NOT NULL;
