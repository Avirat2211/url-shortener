package ratelimit

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestBurstThenRefill(t *testing.T) {
	now := time.Unix(1000, 0)
	l := New(6) // one token every 10s
	l.now = func() time.Time { return now }
	for i := range 6 {
		if ok, _ := l.Allow("a"); !ok {
			t.Fatalf("request %d refused within burst", i)
		}
	}
	ok, retry := l.Allow("a")
	if ok || retry < 9*time.Second || retry > 11*time.Second {
		t.Fatalf("over burst: ok=%v retry=%v, want refusal for ~10s", ok, retry)
	}
	if ok, _ := l.Allow("b"); !ok {
		t.Fatal("keys share a bucket")
	}
	now = now.Add(11 * time.Second)
	if ok, _ := l.Allow("a"); !ok {
		t.Fatal("not refilled")
	}
	if ok, _ := l.Allow("a"); ok {
		t.Fatal("refilled more than one token")
	}
}

func TestIdleKeysAreDropped(t *testing.T) {
	now := time.Unix(1000, 0)
	l := New(5)
	l.now = func() time.Time { return now }
	l.Allow("old")
	now = now.Add(2 * time.Minute)
	l.Allow("new")
	if _, ok := l.buckets["old"]; ok || len(l.buckets) != 1 {
		t.Fatalf("buckets = %v", l.buckets)
	}
}

func TestZeroDisables(t *testing.T) {
	l := New(0)
	for range 1000 {
		if ok, _ := l.Allow("a"); !ok {
			t.Fatal("disabled limiter refused a request")
		}
	}
}

func TestConcurrentAllow(t *testing.T) {
	l := New(50)
	fixed := time.Now()
	l.now = func() time.Time { return fixed }
	var allowed atomic.Int32
	var wg sync.WaitGroup
	for range 200 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ok, _ := l.Allow("a"); ok {
				allowed.Add(1)
			}
		}()
	}
	wg.Wait()
	if n := allowed.Load(); n != 50 {
		t.Fatalf("%d allowed, want 50", n)
	}
}
