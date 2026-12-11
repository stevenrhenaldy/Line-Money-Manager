-- 011_ledgers.sql
-- Separate ledgers (books), each with its own currency. Amounts are never converted
-- between ledgers. Every user always has an active ledger; existing data moves into a
-- default ledger that uses the user's current currency, so nothing changes for users
-- who never create a second ledger.

CREATE TABLE IF NOT EXISTS ledgers (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- Empty name means "show the currency code" (the default ledger is created unnamed).
    name VARCHAR(64) NOT NULL DEFAULT '',
    -- NULL only until a user who is still onboarding picks a currency.
    currency_id BIGINT REFERENCES currencies (id) ON DELETE SET NULL,
    archived BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_ledgers_user ON ledgers (user_id, id);

ALTER TABLE users ADD COLUMN IF NOT EXISTS active_ledger_id BIGINT REFERENCES ledgers (id) ON DELETE SET NULL;

-- One default ledger per existing user, in their current currency.
INSERT INTO ledgers (user_id, name, currency_id)
SELECT u.id, '', u.currency_id
FROM users u
WHERE NOT EXISTS (SELECT 1 FROM ledgers l WHERE l.user_id = u.id);

UPDATE users u
SET active_ledger_id = (SELECT MIN(l.id) FROM ledgers l WHERE l.user_id = u.id)
WHERE u.active_ledger_id IS NULL;

-- Ledger-scoped data. Backfilled into each user's default ledger, then required.
ALTER TABLE transactions ADD COLUMN IF NOT EXISTS ledger_id BIGINT REFERENCES ledgers (id) ON DELETE CASCADE;
UPDATE transactions t SET ledger_id = u.active_ledger_id FROM users u WHERE t.user_id = u.id AND t.ledger_id IS NULL;
ALTER TABLE transactions ALTER COLUMN ledger_id SET NOT NULL;
CREATE INDEX IF NOT EXISTS idx_transactions_ledger_date ON transactions (ledger_id, date DESC);

ALTER TABLE budgets ADD COLUMN IF NOT EXISTS ledger_id BIGINT REFERENCES ledgers (id) ON DELETE CASCADE;
UPDATE budgets b SET ledger_id = u.active_ledger_id FROM users u WHERE b.user_id = u.id AND b.ledger_id IS NULL;
ALTER TABLE budgets ALTER COLUMN ledger_id SET NOT NULL;
-- Budgets are unique per ledger now, not per user.
DROP INDEX IF EXISTS idx_budgets_user_overall;
DROP INDEX IF EXISTS idx_budgets_user_category;
CREATE UNIQUE INDEX IF NOT EXISTS idx_budgets_ledger_overall
    ON budgets (ledger_id)
    WHERE category_id IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS idx_budgets_ledger_category
    ON budgets (ledger_id, category_id)
    WHERE category_id IS NOT NULL;

ALTER TABLE recurring_transactions ADD COLUMN IF NOT EXISTS ledger_id BIGINT REFERENCES ledgers (id) ON DELETE CASCADE;
UPDATE recurring_transactions r SET ledger_id = u.active_ledger_id FROM users u WHERE r.user_id = u.id AND r.ledger_id IS NULL;
ALTER TABLE recurring_transactions ALTER COLUMN ledger_id SET NOT NULL;

ALTER TABLE debts ADD COLUMN IF NOT EXISTS ledger_id BIGINT REFERENCES ledgers (id) ON DELETE CASCADE;
UPDATE debts d SET ledger_id = u.active_ledger_id FROM users u WHERE d.user_id = u.id AND d.ledger_id IS NULL;
ALTER TABLE debts ALTER COLUMN ledger_id SET NOT NULL;
CREATE INDEX IF NOT EXISTS idx_debts_ledger_status_date ON debts (ledger_id, status, date DESC);
