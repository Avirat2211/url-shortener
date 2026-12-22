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

// tombstoneTTL is how long a deleted code is pinned as missing. It must exceed
// resolveTimeout: see Delete.
const (
	resolveTimeout = 2 * time.Second
	tombstoneTTL   = time.Minute
)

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

func (c *Cached) Create(ctx context.Context, owner Owner, longURL string) (string, error) {
	code, err := c.next.Create(ctx, owner, longURL)
	if err != nil {
		return "", err
	}
	// Drop any "not found" entry left by someone trying this code earlier. The
	// URL itself is cached on first use, not here: writing it now could undo a
	// concurrent Delete of the same link.
	if err := c.rdb.Del(ctx, cacheKey(code)).Err(); err != nil {
		c.log.Warn("cache delete failed", "code", code, "err", err)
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
		dctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), resolveTimeout)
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

// set caches a value read from the database, unless the key already has one: an
// existing entry may be a tombstone written since that read.
func (c *Cached) set(ctx context.Context, code, val string, ttl time.Duration) {
	if err := c.rdb.SetNX(ctx, cacheKey(code), val, ttl).Err(); err != nil {
		c.log.Warn("cache set failed", "code", code, "err", err)
	}
}

func (c *Cached) List(ctx context.Context, accountID int64, before string, limit int) ([]Link, error) {
	return c.next.List(ctx, accountID, before, limit)
}

// Delete removes the link and replaces its cache entry with a "not found"
// tombstone. Just deleting the entry would race with a Resolve that read the
// row before it was deleted and caches it afterwards, keeping the link alive for
// a full TTL. The tombstone outlives any such Resolve, and set won't replace it.
func (c *Cached) Delete(ctx context.Context, accountID int64, code string) error {
	if err := c.next.Delete(ctx, accountID, code); err != nil {
		return err
	}
	// The row is gone, so finish even if the client has disconnected.
	cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), resolveTimeout)
	defer cancel()
	if err := c.rdb.Set(cctx, cacheKey(code), negativeEntry, tombstoneTTL).Err(); err != nil {
		c.log.Error("deleted link may still redirect until its cache entry expires", "code", code, "err", err)
	}
	return nil
}
