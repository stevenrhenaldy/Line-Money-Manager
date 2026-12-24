-- IOUs of a split that the user chose to delete together with its expense. They stay in Trash as
-- long as the expense does, and come back when it is restored. IOUs deleted on their own page are
-- still removed at once.
ALTER TABLE debts ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ NULL;

CREATE INDEX IF NOT EXISTS idx_debts_deleted_at ON debts (deleted_at) WHERE deleted_at IS NOT NULL;
