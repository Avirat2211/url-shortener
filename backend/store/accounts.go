package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/lib/pq"
)

const uniqueViolation = "23505"

type User struct {
	ID           int64
	Email        string
	PasswordHash string
}

// CreateUser adds an account, or returns ErrEmailTaken. Email must already be
// lower-cased.
func (p *Postgres) CreateUser(ctx context.Context, email, passwordHash string) (User, error) {
	u := User{Email: email, PasswordHash: passwordHash}
	err := p.db.QueryRowContext(ctx,
		`INSERT INTO users (email, password_hash) VALUES ($1, $2) RETURNING id`,
		email, passwordHash).Scan(&u.ID)
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == uniqueViolation {
		return User{}, ErrEmailTaken
	}
	if err != nil {
		return User{}, fmt.Errorf("insert user: %w", err)
	}
	return u, nil
}

// UserByEmail returns the account, or ErrNotFound.
func (p *Postgres) UserByEmail(ctx context.Context, email string) (User, error) {
	return scanUser(p.db.QueryRowContext(ctx,
		`SELECT id, email, password_hash FROM users WHERE email = $1`, email))
}

// CreateSession stores a session and clears out the user's expired ones.
func (p *Postgres) CreateSession(ctx context.Context, userID int64, tokenHash []byte, expiresAt time.Time) error {
	if _, err := p.db.ExecContext(ctx,
		`DELETE FROM sessions WHERE user_id = $1 AND expires_at <= now()`, userID); err != nil {
		return fmt.Errorf("delete expired sessions: %w", err)
	}
	if _, err := p.db.ExecContext(ctx,
		`INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		tokenHash, userID, expiresAt); err != nil {
		return fmt.Errorf("insert session: %w", err)
	}
	return nil
}

// SessionUser returns the account behind an unexpired session, or ErrNotFound.
func (p *Postgres) SessionUser(ctx context.Context, tokenHash []byte) (User, error) {
	return scanUser(p.db.QueryRowContext(ctx, `
		SELECT u.id, u.email, u.password_hash
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > now()`, tokenHash))
}

// DeleteSession ends a session. Ending one that doesn't exist is not an error.
func (p *Postgres) DeleteSession(ctx context.Context, tokenHash []byte) error {
	if _, err := p.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = $1`, tokenHash); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

func scanUser(row *sql.Row) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Email, &u.PasswordHash)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("select user: %w", err)
	}
	return u, nil
}
