// Package store persists URL mappings. Postgres is the source of truth;
// Cached adds an optional Redis read-through cache in front of it.
package store

import (
	"context"
	"errors"
)

var ErrNotFound = errors.New("store: short code not found")

type Store interface {
	// Create returns the short code for (userID, longURL), creating it if it
	// does not exist yet. It is idempotent and safe under concurrency.
	Create(ctx context.Context, userID, longURL string) (code string, err error)
	// Resolve returns the long URL for code, or ErrNotFound.
	Resolve(ctx context.Context, code string) (longURL string, err error)
}
