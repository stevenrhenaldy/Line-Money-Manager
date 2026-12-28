-- Lets an assistant connect by sign-in (OAuth) instead of a pasted token. Such a connection is a
-- row in api_tokens too: token_hash is then a short-lived access token that refresh_hash renews.
ALTER TABLE api_tokens ADD COLUMN IF NOT EXISTS client_hash CHAR(64);
ALTER TABLE api_tokens ADD COLUMN IF NOT EXISTS access_expires_at TIMESTAMPTZ;
ALTER TABLE api_tokens ADD COLUMN IF NOT EXISTS refresh_hash CHAR(64);
ALTER TABLE api_tokens ADD COLUMN IF NOT EXISTS previous_refresh_hash CHAR(64);
ALTER TABLE api_tokens ADD COLUMN IF NOT EXISTS refreshed_at TIMESTAMPTZ;

CREATE UNIQUE INDEX IF NOT EXISTS idx_api_tokens_refresh ON api_tokens (refresh_hash);
CREATE INDEX IF NOT EXISTS idx_api_tokens_previous_refresh ON api_tokens (previous_refresh_hash);

-- One-time codes an assistant trades for its tokens. They live about a minute.
CREATE TABLE IF NOT EXISTS oauth_codes (
    code_hash CHAR(64) PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    client_hash CHAR(64) NOT NULL,
    client_name VARCHAR(50) NOT NULL,
    redirect_uri TEXT NOT NULL,
    code_challenge CHAR(43) NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_oauth_codes_user ON oauth_codes (user_id);
CREATE INDEX IF NOT EXISTS idx_oauth_codes_expires ON oauth_codes (expires_at);
