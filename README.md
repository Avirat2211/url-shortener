# URL Shortener
A URL shortener built with Go (Gin Framework), Redis and PostgreSQL for the backend, along with a React+TypeScript frontend

## Features
- Shorten long URLs quickly
- Redirect short URLs to their original destinations
- Frontend built using React and TypeScript

## Tech Stack
### Backend:
- Go(Gin Framework)
- Redis
- PostgreSQL
### Frontend:
- React
- TypeScript
- Tailwind CSS with shadcn/ui (Radix) components
- Axios

## How it works
- **Short codes** come from a Postgres sequence ID run through a keyed 40-bit Feistel permutation, then base62-encoded to 7 characters. Codes never collide (each ID maps to exactly one code) and aren't sequential, so they can't be guessed by counting up.
- **Postgres is the source of truth.** A unique index on `(user_id, sha256(long_url))` dedups per user; concurrent identical requests resolve to one row via `INSERT … ON CONFLICT`.
- **Redis is an optional read-through cache.** Writes go to Postgres first, then the cache. Concurrent misses on the same code share one DB query (singleflight), unknown codes are cached briefly as "not found", and if Redis is down requests fall back to Postgres.
- **Redirects use 302**, not 301, so browsers don't cache them permanently. That keeps future analytics, expiry and edits possible.
- Schema changes are versioned migrations in `backend/migrations/`, applied automatically on startup.

## API Endpoints
1. Create Short URL

   POST `/create-short-url`

   Request Body:
   ```json
   {
     "long_url": "https://abcs.efg",
     "user_id": "123424525"
   }
   ```
   Response `200`:
   ```json
   {
     "message": "short url created successfully",
     "short_url": "http://localhost:9808/aZ3kP9q"
   }
   ```
   `long_url` must be an absolute `http(s)` URL (max 2048 chars) not pointing at this service. Invalid input returns `400` with `{"error": "..."}`. A body over 16 KB returns `413`.
   The same `(user_id, long_url)` always returns the same short URL. `user_id` is not authenticated yet; it is a placeholder until auth exists. The frontend sends a random ID it keeps in the browser's `localStorage`.

2. Redirect

    GET `/:shortUrl` → `302` to the original URL, or `404`.

3. Health

    GET `/healthz` → `200` while the process is up.
    GET `/readyz` → `200` when Postgres is reachable, otherwise `503`. Redis is reported as `degraded` but doesn't fail readiness.

## Setup Instructions
0. Clone the repository
   
   ```bash
   git clone https://github.com/Avirat2211/url-shortener.git
   cd url-shortener
   ```
### Backend Setup
0. Ensure you have Docker and Docker Compose installed
1. Create the env file

   ```bash
   cd backend
   cp .env.example .env
   ```
   Then set `SHORTCODE_SECRET` (at least 16 random characters; never change it once you have data), `POSTGRES_PASSWORD` and `REDIS_PASSWORD`. Every variable is documented in `.env.example`.
2. Build and run the containers

   ```bash
   docker-compose up --build
   ```

   To stop the containers:
   ```bash
   docker-compose down
   ```
   Postgres (`5433`) and Redis (`6380`) are published on `127.0.0.1` only, for local debugging.

### Tests
```bash
cd backend
go test ./...
# Postgres integration tests (skipped unless a database is given):
TEST_POSTGRES_DSN='postgres://USER:PASS@localhost:5433/DB?sslmode=disable' go test ./store
```

### Load tests ([k6](https://k6.io))
```bash
k6 run -e BASE_URL=http://localhost:9808 loadtest/create.js     # new URL each request
k6 run -e BASE_URL=http://localhost:9808 loadtest/redirect.js   # resolves a pool of codes
```
`VUS`, `DURATION` and `POOL` can be overridden with `-e`.

### Frontend Setup
1. Navigate to frontend Directory
   
   ```bash
   cd frontend
   ```
3. Install Dependencies
   
   ```bash
   npm install
   ```
5. Setup .env file
   
   Create .env file in frontend with:
   
   ```env
   VITE_BACKEND_URL=http://localhost:9808
   ```
7. Start the frontend
   
   ```bash
   npm run dev
   ```
   
