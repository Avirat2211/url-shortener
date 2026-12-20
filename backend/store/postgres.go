package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Avirat2211/url-shortener/config"
	"github.com/Avirat2211/url-shortener/migrations"
	"github.com/Avirat2211/url-shortener/shortener"
	"github.com/golang-migrate/migrate/v4"
	migratepg "github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	_ "github.com/lib/pq"
)

// OpenPostgres opens a pooled connection and verifies it is reachable.
func OpenPostgres(ctx context.Context, cfg config.Postgres) (*sql.DB, error) {
	db, err := sql.Open("postgres", cfg.DSN())
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	db.SetMaxOpenConns(cfg.MaxOpenConns)
	db.SetMaxIdleConns(cfg.MaxIdleConns)
	db.SetConnMaxLifetime(cfg.ConnMaxLifetime)
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return db, nil
}

// Migrate applies all pending schema migrations. It takes a Postgres advisory
// lock, so concurrent replicas starting together are safe.
func Migrate(db *sql.DB) error {
	src, err := iofs.New(migrations.FS, ".")
	if err != nil {
		return fmt.Errorf("load migrations: %w", err)
	}
	drv, err := migratepg.WithInstance(db, &migratepg.Config{})
	if err != nil {
		return fmt.Errorf("migration driver: %w", err)
	}
	m, err := migrate.NewWithInstance("iofs", src, "postgres", drv)
	if err != nil {
		return fmt.Errorf("init migrations: %w", err)
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("apply migrations: %w", err)
	}
	return nil
}

type Postgres struct {
	db  *sql.DB
	enc *shortener.Encoder
}

func NewPostgres(db *sql.DB, enc *shortener.Encoder) *Postgres {
	return &Postgres{db: db, enc: enc}
}

func (p *Postgres) Create(ctx context.Context, userID, longURL string) (string, error) {
	hash := sha256.Sum256([]byte(longURL))

	// Fast path: already shortened by this user. Avoids burning a sequence
	// value on every repeat request.
	var code string
	err := p.db.QueryRowContext(ctx,
		`SELECT short_code FROM urls WHERE user_id = $1 AND long_url_hash = $2`,
		userID, hash[:]).Scan(&code)
	if err == nil {
		return code, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("lookup existing: %w", err)
	}

	var id int64
	if err := p.db.QueryRowContext(ctx, `SELECT nextval('urls_id_seq')`).Scan(&id); err != nil {
		return "", fmt.Errorf("allocate id: %w", err)
	}
	code, err = p.enc.Encode(uint64(id))
	if err != nil {
		return "", err
	}

	// If a concurrent request inserted the same (user, URL) between our
	// lookup and here, ON CONFLICT returns that row's code instead. The no-op
	// update is what makes RETURNING yield the existing row.
	err = p.db.QueryRowContext(ctx, `
		INSERT INTO urls (id, short_code, long_url, long_url_hash, user_id)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (user_id, long_url_hash) DO UPDATE SET user_id = EXCLUDED.user_id
		RETURNING short_code`,
		id, code, longURL, hash[:], userID).Scan(&code)
	if err != nil {
		return "", fmt.Errorf("insert url: %w", err)
	}
	return code, nil
}

func (p *Postgres) Resolve(ctx context.Context, code string) (string, error) {
	var longURL string
	err := p.db.QueryRowContext(ctx, `
		SELECT long_url FROM urls
		WHERE short_code = $1 AND (expires_at IS NULL OR expires_at > now())`,
		code).Scan(&longURL)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("resolve: %w", err)
	}
	return longURL, nil
}
