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

func (s *countingStore) Create(_ context.Context, _ Owner, longURL string) (string, error) {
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

func (s *countingStore) List(context.Context, int64, string, int) ([]Link, error) { return nil, nil }

func (s *countingStore) Delete(_ context.Context, _ int64, code string) error {
	if _, ok := s.urls[code]; !ok {
		return ErrNotFound
	}
	delete(s.urls, code)
	return nil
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
	if _, err := c.Create(ctx, Owner{AnonID: "u"}, "https://new.com"); err != nil {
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
	if _, err := c.Create(ctx, Owner{AnonID: "u"}, "https://x.com"); err != nil {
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

func TestDeleteStopsCachedLink(t *testing.T) {
	next := &countingStore{urls: map[string]string{"abc": "https://e.com"}}
	c, _ := newCached(t, next)
	ctx := context.Background()
	if _, err := c.Resolve(ctx, "abc"); err != nil { // now cached
		t.Fatal(err)
	}
	if err := c.Delete(ctx, 1, "abc"); err != nil {
		t.Fatal(err)
	}
	if u, err := c.Resolve(ctx, "abc"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Resolve after delete = %q, %v", u, err)
	}
}

// staleStore's Resolve reads the row, then pauses before returning it.
type staleStore struct {
	countingStore
	read, resume chan struct{}
}

func (s *staleStore) Resolve(_ context.Context, code string) (string, error) {
	u, ok := s.urls[code]
	close(s.read)
	<-s.resume
	if !ok {
		return "", ErrNotFound
	}
	return u, nil
}

func TestDeleteWinsOverResolveInFlight(t *testing.T) {
	next := &staleStore{
		countingStore: countingStore{urls: map[string]string{"abc": "https://e.com"}},
		read:          make(chan struct{}), resume: make(chan struct{}),
	}
	c, mr := newCached(t, next)
	ctx := context.Background()
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = c.Resolve(ctx, "abc")
	}()
	<-next.read
	if err := c.Delete(ctx, 1, "abc"); err != nil {
		t.Fatal(err)
	}
	close(next.resume)
	<-done
	if v, _ := mr.Get(cacheKey("abc")); v != negativeEntry {
		t.Fatalf("cache holds %q after delete; the stale read revived the link", v)
	}
}

func TestDeleteWithRedisDown(t *testing.T) {
	next := &countingStore{urls: map[string]string{"abc": "https://e.com"}}
	c, mr := newCached(t, next)
	mr.Close()
	if err := c.Delete(context.Background(), 1, "abc"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Resolve(context.Background(), "abc"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}
