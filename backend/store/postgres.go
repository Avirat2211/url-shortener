package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"math"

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

// Accounts and anonymous clients are deduplicated by different unique indexes,
// so each needs its own pair of statements.
const (
	findByAccount = `SELECT short_code FROM urls WHERE account_id = $1 AND long_url_hash = $2`
	findByAnonID  = `SELECT short_code FROM urls WHERE user_id = $1 AND long_url_hash = $2`

	// If a concurrent request inserted the same (owner, URL) after our lookup,
	// ON CONFLICT returns that row's code instead. The no-op update is what
	// makes RETURNING yield the existing row.
	insertByAccount = `
		INSERT INTO urls (id, short_code, long_url, long_url_hash, account_id)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (account_id, long_url_hash) WHERE account_id IS NOT NULL
		DO UPDATE SET account_id = EXCLUDED.account_id
		RETURNING short_code`
	insertByAnonID = `
		INSERT INTO urls (id, short_code, long_url, long_url_hash, user_id)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (user_id, long_url_hash) DO UPDATE SET user_id = EXCLUDED.user_id
		RETURNING short_code`
)

func (p *Postgres) Create(ctx context.Context, owner Owner, longURL string) (string, error) {
	find, insert, ownerID := findByAnonID, insertByAnonID, any(owner.AnonID)
	if owner.AccountID != 0 {
		find, insert, ownerID = findByAccount, insertByAccount, owner.AccountID
	}
	hash := sha256.Sum256([]byte(longURL))

	// Fast path: already shortened by this owner. Avoids burning a sequence
	// value on every repeat request.
	var code string
	err := p.db.QueryRowContext(ctx, find, ownerID, hash[:]).Scan(&code)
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
	if err := p.db.QueryRowContext(ctx, insert, id, code, longURL, hash[:], ownerID).Scan(&code); err != nil {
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

func (p *Postgres) List(ctx context.Context, accountID int64, before string, limit int) ([]Link, error) {
	// The cursor is decoded rather than looked up, so paging still works after
	// the link it names has been deleted.
	beforeID := int64(math.MaxInt64)
	if before != "" {
		id, err := p.enc.Decode(before)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrBadCursor, err)
		}
		beforeID = int64(id)
	}
	rows, err := p.db.QueryContext(ctx, `
		SELECT short_code, long_url, created_at FROM urls
		WHERE account_id = $1 AND id < $2
		ORDER BY id DESC LIMIT $3`, accountID, beforeID, limit)
	if err != nil {
		return nil, fmt.Errorf("list urls: %w", err)
	}
	defer rows.Close()
	var links []Link
	for rows.Next() {
		var l Link
		if err := rows.Scan(&l.Code, &l.LongURL, &l.CreatedAt); err != nil {
			return nil, fmt.Errorf("list urls: %w", err)
		}
		links = append(links, l)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list urls: %w", err)
	}
	return links, nil
}

func (p *Postgres) Delete(ctx context.Context, accountID int64, code string) error {
	res, err := p.db.ExecContext(ctx,
		`DELETE FROM urls WHERE short_code = $1 AND account_id = $2`, code, accountID)
	if err != nil {
		return fmt.Errorf("delete url: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete url: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
