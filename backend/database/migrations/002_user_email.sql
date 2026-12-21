-- The user's own email address, used to send exports. It is only ever stored after the user has
-- proved they can read it, so a non-empty value is a verified address. Not unique on purpose:
-- it is not used to sign in, and refusing a taken address would reveal who else uses the app.
ALTER TABLE users ADD COLUMN IF NOT EXISTS email VARCHAR(254) NOT NULL DEFAULT '';
