CREATE TABLE IF NOT EXISTS invoice_draws (
  id BIGSERIAL PRIMARY KEY,
  year INT NOT NULL,
  start_month SMALLINT NOT NULL CHECK (start_month IN (1, 3, 5, 7, 9, 11)),
  special_prize VARCHAR(8) NOT NULL DEFAULT '',
  grand_prize VARCHAR(8) NOT NULL DEFAULT '',
  first_prizes JSONB NOT NULL DEFAULT '[]'::jsonb,
  published_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  UNIQUE (year, start_month)
);
