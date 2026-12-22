package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/Avirat2211/url-shortener/shortener"
)

// Integration tests. Run against a disposable database, e.g. the compose one:
//
//	TEST_POSTGRES_DSN='postgres://user:pass@localhost:5433/db?sslmode=disable' go test ./store
func testPostgres(t *testing.T) (*Postgres, *sql.DB) {
	t.Helper()
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN not set")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	// Bound the pool like the real server does; otherwise the concurrency test
	// opens one connection per goroutine and exhausts max_connections.
	db.SetMaxOpenConns(10)
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	return NewPostgres(db, shortener.NewEncoder("test-secret-0123456789")), db
}

func TestPostgresCreateResolve(t *testing.T) {
	p, _ := testPostgres(t)
	ctx := context.Background()
	url := fmt.Sprintf("https://example.com/it/%d", time.Now().UnixNano())

	a1, err := p.Create(ctx, Owner{AnonID: "alice"}, url)
	if err != nil {
		t.Fatal(err)
	}
	a2, _ := p.Create(ctx, Owner{AnonID: "alice"}, url)
	b, _ := p.Create(ctx, Owner{AnonID: "bob"}, url)
	if a1 != a2 {
		t.Errorf("same user+url gave %q then %q", a1, a2)
	}
	if a1 == b {
		t.Errorf("different users share code %q", a1)
	}
	if got, err := p.Resolve(ctx, a1); err != nil || got != url {
		t.Errorf("Resolve(%q) = %q, %v", a1, got, err)
	}
	if _, err := p.Resolve(ctx, "zzzzzzz"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Resolve(missing) err = %v", err)
	}
}

func TestPostgresConcurrentCreateIsDeduplicated(t *testing.T) {
	p, db := testPostgres(t)
	url := fmt.Sprintf("https://example.com/race/%d", time.Now().UnixNano())

	var wg sync.WaitGroup
	codes := make([]string, 100)
	for i := range codes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			c, err := p.Create(context.Background(), Owner{AnonID: "racer"}, url)
			if err != nil {
				t.Error(err)
			}
			codes[i] = c
		}(i)
	}
	wg.Wait()
	for _, c := range codes {
		if c != codes[0] {
			t.Fatalf("concurrent creates returned different codes: %q vs %q", codes[0], c)
		}
	}
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM urls WHERE user_id = 'racer' AND long_url = $1`, url).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("%d rows for one (user, url), want 1", n)
	}
}
