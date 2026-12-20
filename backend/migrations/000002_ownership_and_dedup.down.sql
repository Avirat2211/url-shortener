DROP INDEX IF EXISTS urls_user_long_url_key;
ALTER TABLE urls DROP COLUMN IF EXISTS expires_at;
ALTER TABLE urls DROP COLUMN IF EXISTS created_at;
ALTER TABLE urls DROP COLUMN IF EXISTS long_url_hash;
ALTER TABLE urls DROP COLUMN IF EXISTS user_id;
ALTER INDEX urls_short_code_key RENAME TO urls_short_url_key;
ALTER TABLE urls RENAME COLUMN short_code TO short_url;
