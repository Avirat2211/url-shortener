-- Emails are lower-cased by the application before they are stored.
CREATE TABLE users (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    email TEXT NOT NULL CONSTRAINT users_email_key UNIQUE,
    password_hash TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Only a hash of each token is kept, so a leaked table can't be used to sign in.
CREATE TABLE sessions (
    token_hash BYTEA PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX sessions_user_id_idx ON sessions (user_id);

-- Links made while signed in. This is separate from user_id, which is whatever
-- an anonymous client sent, so no client-chosen value can match an account.
-- A row has at most one of the two.
ALTER TABLE urls ADD COLUMN account_id BIGINT REFERENCES users (id) ON DELETE CASCADE;
ALTER TABLE urls ADD CONSTRAINT urls_one_owner CHECK (user_id IS NULL OR account_id IS NULL);

-- One short code per (account, URL), and newest-first listing.
CREATE UNIQUE INDEX urls_account_long_url_key ON urls (account_id, long_url_hash) WHERE account_id IS NOT NULL;
CREATE INDEX urls_account_id_idx ON urls (account_id, id DESC) WHERE account_id IS NOT NULL;
