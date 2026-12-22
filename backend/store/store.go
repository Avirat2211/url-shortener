// Package store persists URL mappings and accounts. Postgres is the source of
// truth; Cached adds an optional Redis read-through cache for URL lookups.
package store

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound   = errors.New("store: not found")
	ErrEmailTaken = errors.New("store: email already registered")
	ErrBadCursor  = errors.New("store: invalid cursor")
)

// Owner says who a link belongs to: an account, or else an anonymous client.
type Owner struct {
	AccountID int64  // 0 when signed out
	AnonID    string // sent by the client and unverified; ignored if AccountID is set
}

type Link struct {
	Code      string
	LongURL   string
	CreatedAt time.Time
}

type Store interface {
	// Create returns the short code for (owner, longURL), creating it if it
	// does not exist yet. It is idempotent and safe under concurrency.
	Create(ctx context.Context, owner Owner, longURL string) (code string, err error)
	// Resolve returns the long URL for code, or ErrNotFound.
	Resolve(ctx context.Context, code string) (longURL string, err error)
	// List returns up to limit of the account's links, newest first, starting
	// after the link whose code is before, or at the newest if before is empty.
	List(ctx context.Context, accountID int64, before string, limit int) ([]Link, error)
	// Delete removes the account's link. It returns ErrNotFound if there is no
	// such link or it isn't theirs. Codes are never reused.
	Delete(ctx context.Context, accountID int64, code string) error
}
