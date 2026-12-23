-- The expense that holds the user's own share when a bill was split, so one Undo can remove the
-- expense and its IOUs together. The IOUs stay when only the expense is deleted.
ALTER TABLE debts ADD COLUMN IF NOT EXISTS split_transaction_id UUID REFERENCES transactions (id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_debts_split_transaction ON debts (split_transaction_id) WHERE split_transaction_id IS NOT NULL;
