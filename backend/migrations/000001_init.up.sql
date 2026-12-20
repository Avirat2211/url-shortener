-- Baseline: the schema the service originally created at startup.
CREATE TABLE IF NOT EXISTS urls (
    id SERIAL PRIMARY KEY,
    short_url VARCHAR(255) UNIQUE NOT NULL,
    long_url TEXT NOT NULL
);
