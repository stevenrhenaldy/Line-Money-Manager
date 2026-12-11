-- 009_merchant_category_rules.sql
-- Per-user merchant-to-category auto-categorization rules (store names or tax:<8-digit 統編>).

CREATE TABLE IF NOT EXISTS merchant_category_rules (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    merchant_key VARCHAR(128) NOT NULL,
    display_pattern VARCHAR(128) NOT NULL,
    category_id BIGINT NOT NULL REFERENCES categories(id) ON DELETE CASCADE,
    hit_count INTEGER NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_merchant_rules_user_key UNIQUE (user_id, merchant_key)
);

CREATE INDEX IF NOT EXISTS idx_merchant_rules_user_id ON merchant_category_rules (user_id);
