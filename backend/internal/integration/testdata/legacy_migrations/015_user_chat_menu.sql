-- 015_user_chat_menu.sql
-- Per-user LINE chat menu choice (auto, light or dark), the web app theme last reported,
-- and the rich menu last linked in LINE so unchanged links are skipped.

ALTER TABLE users ADD COLUMN IF NOT EXISTS chat_menu_theme VARCHAR(8) NOT NULL DEFAULT 'auto';
ALTER TABLE users ADD COLUMN IF NOT EXISTS chat_menu_app_theme VARCHAR(8) NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN IF NOT EXISTS rich_menu_id VARCHAR(64) NOT NULL DEFAULT '';
