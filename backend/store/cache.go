package store

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/go-redis/redis/v8"
	"golang.org/x/sync/singleflight"
)

// negativeEntry marks a code known not to exist. A real URL can never be
// this value because URLs are validated as http(s) before being stored.
const negativeEntry = "\x00"

// Cached is a read-through Redis cache in front of another Store.
// Redis is strictly optional: every Redis error is logged and the request
// falls through to the underlying store, so a cache outage costs latency,
// not availability.
type Cached struct {
	next   Store
	rdb    *redis.Client
	ttl    time.Duration
	negTTL time.Duration
	log    *slog.Logger
	group  singleflight.Group
}

func NewCached(next Store, rdb *redis.Client, ttl, negTTL time.Duration, log *slog.Logger) *Cached {
	return &Cached{next: next, rdb: rdb, ttl: ttl, negTTL: negTTL, log: log}
}

func cacheKey(code string) string { return "url:" + code }

func (c *Cached) Create(ctx context.Context, userID, longURL string) (string, error) {
	code, err := c.next.Create(ctx, userID, longURL)
	if err != nil {
		return "", err
	}
	// Written after the DB commit, so the cache never holds a mapping the DB
	// lacks. Also overwrites any negative entry for this code.
	if err := c.rdb.Set(ctx, cacheKey(code), longURL, c.ttl).Err(); err != nil {
		c.log.Warn("cache set failed", "code", code, "err", err)
	}
	return code, nil
}

func (c *Cached) Resolve(ctx context.Context, code string) (string, error) {
	v, err := c.rdb.Get(ctx, cacheKey(code)).Result()
	switch {
	case err == nil && v == negativeEntry:
		return "", ErrNotFound
	case err == nil:
		return v, nil
	case !errors.Is(err, redis.Nil):
		c.log.Warn("cache get failed, falling back to database", "code", code, "err", err)
	}

	// Collapse concurrent misses for the same code into one DB query (prevents
	// a stampede when a hot key expires). The shared call must not die with
	// whichever caller happened to start it, so it gets its own context.
	res, err, _ := c.group.Do(code, func() (any, error) {
		dctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		longURL, err := c.next.Resolve(dctx, code)
		switch {
		case errors.Is(err, ErrNotFound):
			c.set(dctx, code, negativeEntry, c.negTTL)
		case err == nil:
			c.set(dctx, code, longURL, c.ttl)
		}
		return longURL, err
	})
	if err != nil {
		return "", err
	}
	return res.(string), nil
}

func (c *Cached) set(ctx context.Context, code, val string, ttl time.Duration) {
	if err := c.rdb.Set(ctx, cacheKey(code), val, ttl).Err(); err != nil {
		c.log.Warn("cache set failed", "code", code, "err", err)
	}
}
