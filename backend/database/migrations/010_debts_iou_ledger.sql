-- 010_debts_iou_ledger.sql
-- Dedicated lending & borrowing (IOU) ledger isolated from monthly income/expense analytics.

CREATE TABLE IF NOT EXISTS debts (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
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

CREATE INDEX IF NOT EXISTS idx_debts_user_status_date ON debts (user_id, status, date DESC);
CREATE INDEX IF NOT EXISTS idx_debts_user_counterparty ON debts (user_id, counterparty_key);

CREATE TABLE IF NOT EXISTS debt_payments (
    id BIGSERIAL PRIMARY KEY,
    debt_id BIGINT NOT NULL REFERENCES debts (id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    amount NUMERIC(14, 2) NOT NULL CHECK (amount > 0),
    date DATE NOT NULL,
    note TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_debt_payments_debt ON debt_payments (debt_id, date DESC);
