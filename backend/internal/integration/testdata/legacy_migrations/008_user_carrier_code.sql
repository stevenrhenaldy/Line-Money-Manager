-- 008_user_carrier_code.sql
-- Store optional Taiwan e-Invoice mobile carrier barcode (/XXXXXXX) per user.

ALTER TABLE users
    ADD COLUMN IF NOT EXISTS carrier_code VARCHAR(16) NOT NULL DEFAULT '';
