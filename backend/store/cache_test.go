package store

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/go-redis/redis/v8"
)

type countingStore struct {
	urls  map[string]string
	calls atomic.Int32
	delay time.Duration
}

func (s *countingStore) Create(_ context.Context, _, longURL string) (string, error) {
	s.urls["code123"] = longURL
	return "code123", nil
}

func (s *countingStore) Resolve(_ context.Context, code string) (string, error) {
	s.calls.Add(1)
	time.Sleep(s.delay)
	if u, ok := s.urls[code]; ok {
		return u, nil
	}
	return "", ErrNotFound
}

func newCached(t *testing.T, next Store) (*Cached, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr(), DialTimeout: 100 * time.Millisecond, ReadTimeout: 100 * time.Millisecond, MaxRetries: -1})
	t.Cleanup(func() { rdb.Close() })
	return NewCached(next, rdb, time.Hour, time.Minute, slog.New(slog.NewTextHandler(io.Discard, nil))), mr
}

func TestCacheHitAfterMiss(t *testing.T) {
	next := &countingStore{urls: map[string]string{"abc": "https://e.com"}}
	c, _ := newCached(t, next)
	ctx := context.Background()
	for i := 0; i < 3; i++ {
		if u, err := c.Resolve(ctx, "abc"); err != nil || u != "https://e.com" {
			t.Fatalf("Resolve = %q, %v", u, err)
		}
	}
	if n := next.calls.Load(); n != 1 {
		t.Fatalf("db called %d times, want 1", n)
	}
}

func TestNegativeCaching(t *testing.T) {
	next := &countingStore{urls: map[string]string{}}
	c, _ := newCached(t, next)
	for i := 0; i < 3; i++ {
		if _, err := c.Resolve(context.Background(), "missing"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("want ErrNotFound, got %v", err)
		}
	}
	if n := next.calls.Load(); n != 1 {
		t.Fatalf("db called %d times, want 1", n)
	}
}

func TestCreateOverwritesNegativeEntry(t *testing.T) {
	next := &countingStore{urls: map[string]string{}}
	c, _ := newCached(t, next)
	ctx := context.Background()
	_, _ = c.Resolve(ctx, "code123") // caches "not found"
	if _, err := c.Create(ctx, "u", "https://new.com"); err != nil {
		t.Fatal(err)
	}
	if u, err := c.Resolve(ctx, "code123"); err != nil || u != "https://new.com" {
		t.Fatalf("Resolve after create = %q, %v", u, err)
	}
}

func TestRedisDownFallsBackToStore(t *testing.T) {
	next := &countingStore{urls: map[string]string{"abc": "https://e.com"}}
	c, mr := newCached(t, next)
	mr.Close()
	ctx := context.Background()
	if u, err := c.Resolve(ctx, "abc"); err != nil || u != "https://e.com" {
		t.Fatalf("Resolve with redis down = %q, %v", u, err)
	}
	if _, err := c.Create(ctx, "u", "https://x.com"); err != nil {
		t.Fatalf("Create with redis down: %v", err)
	}
}

func TestStampedeIsCollapsed(t *testing.T) {
	next := &countingStore{urls: map[string]string{"hot": "https://e.com"}, delay: 50 * time.Millisecond}
	c, _ := newCached(t, next)
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := c.Resolve(context.Background(), "hot"); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if n := next.calls.Load(); n != 1 {
		t.Fatalf("db called %d times for 50 concurrent misses, want 1", n)
	}
}
