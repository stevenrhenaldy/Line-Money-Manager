-- Trash for transactions, as notes already have: deleted_at is set while a transaction is in Trash.
-- The server's hourly cleanup removes trashed transactions for good after 30 days.
ALTER TABLE transactions ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ NULL;

CREATE INDEX IF NOT EXISTS idx_transactions_deleted_at ON transactions (deleted_at) WHERE deleted_at IS NOT NULL;

-- The expense recorded when an IOU was settled with "Count as expense", so that undoing the
-- payment can take the expense back too.
ALTER TABLE debt_payments ADD COLUMN IF NOT EXISTS expense_id UUID REFERENCES transactions (id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_debt_payments_expense ON debt_payments (expense_id) WHERE expense_id IS NOT NULL;
