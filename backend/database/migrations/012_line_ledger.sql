-- 012_line_ledger.sql
-- The ledger LINE chat saves to, chosen separately from the ledger the web app shows,
-- so browsing another ledger in the app does not change where quick prompts go.
-- Existing users start with LINE on their current active ledger. NULL follows the
-- active ledger.

ALTER TABLE users ADD COLUMN IF NOT EXISTS line_ledger_id BIGINT REFERENCES ledgers (id) ON DELETE SET NULL;

UPDATE users SET line_ledger_id = active_ledger_id WHERE line_ledger_id IS NULL;
