-- 64-bit IDs (short codes are derived from them).
ALTER TABLE urls ALTER COLUMN id TYPE BIGINT;
ALTER SEQUENCE urls_id_seq AS BIGINT;

ALTER TABLE urls RENAME COLUMN short_url TO short_code;
ALTER INDEX urls_short_url_key RENAME TO urls_short_code_key;

-- Rows created before this migration have no recorded owner (NULL). NULLs are
-- distinct in a unique index, so legacy rows never conflict with new ones.
ALTER TABLE urls ADD COLUMN user_id TEXT;

-- Fixed-size digest so the dedup index works for URLs of any length.
ALTER TABLE urls ADD COLUMN long_url_hash BYTEA;
UPDATE urls SET long_url_hash = sha256(convert_to(long_url, 'UTF8'));
ALTER TABLE urls ALTER COLUMN long_url_hash SET NOT NULL;

ALTER TABLE urls ADD COLUMN created_at TIMESTAMPTZ NOT NULL DEFAULT now();
ALTER TABLE urls ADD COLUMN expires_at TIMESTAMPTZ;

-- One short code per (user, URL); also makes the dedup lookup an index scan.
CREATE UNIQUE INDEX urls_user_long_url_key ON urls (user_id, long_url_hash);
