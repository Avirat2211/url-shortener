# URL Shortener
A URL shortener built with Go (Gin Framework), Redis and PostgreSQL for the backend, along with a React+TypeScript frontend

## Features
- Shorten long URLs quickly
- Redirect short URLs to their original destinations
- Optional accounts: links made while signed in can be listed and deleted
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
- **Deleting a link stops it straight away.** The cache entry is replaced with a short-lived "not found" marker, so a lookup already in progress can't bring the link back. If Redis is unreachable at that moment, an old cache entry can keep redirecting for up to `CACHE_TTL`. Codes are never reused.
- **Accounts** use argon2id password hashes and random session tokens in an `HttpOnly`, `SameSite=Lax` cookie. Only a hash of the token is stored, in Postgres, so signing out ends the session at once.
- **Rate limits** are kept in memory per process: per account when signed in, otherwise per IP address (per /64 for IPv6).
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
   When signed in, the link belongs to the account and `user_id` is ignored. When signed out, `user_id` is required: it is an unverified ID the client picks (the frontend keeps a random one in `localStorage`), and those links can't be listed, deleted or claimed later. The same owner and `long_url` always return the same short URL.

   Over the rate limit it returns `429` with a `Retry-After` header. With an expired session it returns `401` and clears the cookie.

2. Redirect

    GET `/:shortUrl` → `302` to the original URL, or `404`.

3. Health

    GET `/healthz` → `200` while the process is up.
    GET `/readyz` → `200` when Postgres is reachable, otherwise `503`. Redis is reported as `degraded` but doesn't fail readiness.

4. Accounts

   | Endpoint | Body | Response |
   | --- | --- | --- |
   | `POST /api/signup` | `{"email", "password"}` | `201`, signs in. `409` if the email is taken |
   | `POST /api/login` | `{"email", "password"}` | `200`, signs in. `401` if either is wrong |
   | `POST /api/logout` | | `204` |
   | `GET /api/me` | | `200` with `{"user": {"email"}}`, or `{"user": null}` |

   Passwords are 8 to 128 characters. Emails aren't verified and there is no password reset yet.

5. My links (needs a session, otherwise `401`)

   GET `/api/links?before=<cursor>` → 50 links, newest first: `{"links": [{"code", "short_url", "long_url", "created_at"}], "next": "<cursor>" | null}`
   DELETE `/api/links/:code` → `204`, or `404` if it isn't one of yours.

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
   In production, serve the frontend and backend over HTTPS on the same site (for example `example.com` and `api.example.com`), or browsers won't send the session cookie. Behind a reverse proxy, also set `TRUSTED_PROXIES`.

   Postgres (`5433`) and Redis (`6380`) are published on `127.0.0.1` only, for local debugging.

### Tests
```bash
cd backend
go test ./...
# Postgres integration tests (skipped unless a database is given):
TEST_POSTGRES_DSN='postgres://USER:PASS@localhost:5433/DB?sslmode=disable' go test ./store
```

### Load tests ([k6](https://k6.io))
Set `RATE_LIMIT_CREATE=0` in `backend/.env` and restart the backend first, or most requests get `429`.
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
   
