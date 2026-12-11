ALTER TABLE transactions
  ADD COLUMN IF NOT EXISTS invoice_number VARCHAR(16);

CREATE INDEX IF NOT EXISTS idx_transactions_user_invoice
  ON transactions (user_id, invoice_number)
  WHERE invoice_number IS NOT NULL;
