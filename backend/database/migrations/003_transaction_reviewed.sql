-- TRUE when the user chose the category themselves, FALSE when the app guessed it. The review page
-- lists only guessed expenses that ended up in "other expense", so a deliberate choice stays away.
ALTER TABLE transactions ADD COLUMN IF NOT EXISTS reviewed BOOLEAN NOT NULL DEFAULT FALSE;
