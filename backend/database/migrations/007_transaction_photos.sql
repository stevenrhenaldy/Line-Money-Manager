-- Photos kept with transactions, such as receipts. The images themselves are files in PHOTO_DIR,
-- named after user_id and id; the server's hourly cleanup removes files that have no row here.
CREATE TABLE IF NOT EXISTS transaction_photos (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    transaction_id UUID NOT NULL REFERENCES transactions (id) ON DELETE CASCADE,
    size_bytes INTEGER NOT NULL,
    width INTEGER NOT NULL,
    height INTEGER NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_transaction_photos_transaction ON transaction_photos (transaction_id);
CREATE INDEX IF NOT EXISTS idx_transaction_photos_user ON transaction_photos (user_id);

-- Whether the photo of a scanned receipt is kept with its transaction.
ALTER TABLE users ADD COLUMN IF NOT EXISTS keep_receipt_photos BOOLEAN NOT NULL DEFAULT TRUE;
