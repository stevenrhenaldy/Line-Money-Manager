ALTER TABLE categories ADD COLUMN IF NOT EXISTS user_id BIGINT REFERENCES users(id) ON DELETE CASCADE;
ALTER TABLE categories DROP CONSTRAINT IF EXISTS categories_type_name_key;
CREATE UNIQUE INDEX IF NOT EXISTS uq_categories_global_type_name ON categories (type, name) WHERE user_id IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uq_categories_user_type_name ON categories (user_id, type, name) WHERE user_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_categories_user_id ON categories (user_id);
