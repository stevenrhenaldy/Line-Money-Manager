-- 014_ledger_hide_cents.sql
-- Per-ledger choice to show amounts in whole units, for currencies whose cents are
-- rarely used. Only display and entry change; stored amounts are unchanged.

ALTER TABLE ledgers ADD COLUMN IF NOT EXISTS hide_cents BOOLEAN NOT NULL DEFAULT FALSE;
