package store

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

func testUser(t *testing.T, p *Postgres) User {
	t.Helper()
	u, err := p.CreateUser(context.Background(), fmt.Sprintf("%d@example.com", time.Now().UnixNano()), "hash")
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestPostgresUsers(t *testing.T) {
	p, _ := testPostgres(t)
	ctx := context.Background()
	u := testUser(t, p)
	if got, err := p.UserByEmail(ctx, u.Email); err != nil || got != u {
		t.Fatalf("UserByEmail = %+v, %v; want %+v", got, err, u)
	}
	if _, err := p.CreateUser(ctx, u.Email, "other"); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("duplicate email: err = %v", err)
	}
	if _, err := p.UserByEmail(ctx, "nobody@example.com"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing user: err = %v", err)
	}
}

func TestPostgresSessions(t *testing.T) {
	p, db := testPostgres(t)
	ctx := context.Background()
	u := testUser(t, p)
	live, dead := []byte("live"+u.Email), []byte("dead"+u.Email)

	if err := p.CreateSession(ctx, u.ID, dead, time.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := p.SessionUser(ctx, dead); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expired session accepted: err = %v", err)
	}
	if err := p.CreateSession(ctx, u.ID, live, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got, err := p.SessionUser(ctx, live); err != nil || got != u {
		t.Fatalf("SessionUser = %+v, %v", got, err)
	}
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM sessions WHERE user_id = $1`, u.ID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("%d sessions, %v; signing in should have removed the expired one", n, err)
	}
	if err := p.DeleteSession(ctx, live); err != nil {
		t.Fatal(err)
	}
	if _, err := p.SessionUser(ctx, live); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted session accepted: err = %v", err)
	}
}

func TestPostgresAccountLinks(t *testing.T) {
	p, _ := testPostgres(t)
	ctx := context.Background()
	a, b := testUser(t, p), testUser(t, p)
	ownA, ownB := Owner{AccountID: a.ID}, Owner{AccountID: b.ID}

	var codes []string // oldest first
	for i := range 5 {
		code, err := p.Create(ctx, ownA, fmt.Sprintf("https://example.com/%d", i))
		if err != nil {
			t.Fatal(err)
		}
		codes = append(codes, code)
	}
	if again, err := p.Create(ctx, ownA, "https://example.com/0"); err != nil || again != codes[0] {
		t.Fatalf("repeat create = %q, %v; want %q", again, err, codes[0])
	}
	// An anonymous client that names itself after the account's ID gets its own link.
	anon, err := p.Create(ctx, Owner{AnonID: fmt.Sprint(a.ID)}, "https://example.com/0")
	if err != nil || anon == codes[0] {
		t.Fatalf("anonymous create = %q, %v; must not reach the account's link", anon, err)
	}
	other, err := p.Create(ctx, ownB, "https://example.com/0")
	if err != nil || other == codes[0] {
		t.Fatalf("other account got %q, %v", other, err)
	}

	page, err := p.List(ctx, a.ID, "", 2)
	if err != nil || len(page) != 2 || page[0].Code != codes[4] || page[1].Code != codes[3] {
		t.Fatalf("first page = %+v, %v", page, err)
	}
	// Paging continues even if the link the cursor names is deleted meanwhile.
	if err := p.Delete(ctx, a.ID, codes[3]); err != nil {
		t.Fatal(err)
	}
	page, err = p.List(ctx, a.ID, codes[3], 10)
	if err != nil || len(page) != 3 || page[0].Code != codes[2] || page[0].LongURL != "https://example.com/2" {
		t.Fatalf("second page = %+v, %v", page, err)
	}
	if _, err := p.List(ctx, a.ID, "not-a-code", 10); !errors.Is(err, ErrBadCursor) {
		t.Fatalf("bad cursor: err = %v", err)
	}

	for _, code := range []string{other, anon, codes[3], "zzzzzzz"} {
		if err := p.Delete(ctx, a.ID, code); !errors.Is(err, ErrNotFound) {
			t.Errorf("Delete(%q) of a link that isn't theirs: err = %v", code, err)
		}
	}
	if _, err := p.Resolve(ctx, other); err != nil {
		t.Errorf("another account's link stopped working: %v", err)
	}
	if _, err := p.Resolve(ctx, codes[3]); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted link still resolves: %v", err)
	}
	if fresh, err := p.Create(ctx, ownA, "https://example.com/3"); err != nil || fresh == codes[3] {
		t.Errorf("re-created link = %q, %v; deleted codes must not come back", fresh, err)
	}
}

func TestPostgresConcurrentAccountCreateIsDeduplicated(t *testing.T) {
	p, _ := testPostgres(t)
	u := testUser(t, p)
	codes := make([]string, 50)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var err error
			if codes[i], err = p.Create(context.Background(), Owner{AccountID: u.ID}, "https://example.com/race"); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	links, err := p.List(context.Background(), u.ID, "", 10)
	if err != nil || len(links) != 1 {
		t.Fatalf("%d links, %v; want 1", len(links), err)
	}
	for _, c := range codes {
		if c != links[0].Code {
			t.Fatalf("got code %q, stored %q", c, links[0].Code)
		}
	}
}
