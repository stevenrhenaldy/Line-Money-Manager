CREATE TABLE IF NOT EXISTS budgets (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    category_id BIGINT REFERENCES categories (id) ON DELETE CASCADE,
    amount NUMERIC(14, 2) NOT NULL CHECK (amount > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_budgets_user_overall
    ON budgets (user_id)
    WHERE category_id IS NULL;

CREATE UNIQUE INDEX IF NOT EXISTS idx_budgets_user_category
    ON budgets (user_id, category_id)
    WHERE category_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS recurring_transactions (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    type SMALLINT NOT NULL CHECK (type IN (1, 2)),
    category_id BIGINT NOT NULL REFERENCES categories (id) ON DELETE RESTRICT,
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

CREATE INDEX IF NOT EXISTS idx_recurring_active_next
    ON recurring_transactions (active, next_run_date);
