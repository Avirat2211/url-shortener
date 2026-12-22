-- Links made by accounts keep redirecting but lose their owner.
ALTER TABLE urls DROP COLUMN IF EXISTS account_id;
ALTER TABLE urls DROP CONSTRAINT IF EXISTS urls_one_owner;
DROP TABLE IF EXISTS sessions;
DROP TABLE IF EXISTS users;
