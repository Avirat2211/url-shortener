package shortener

import (
	"errors"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	e := NewEncoder("test-secret-0123456789")
	for _, id := range []uint64{0, 1, 2, 61, 62, 12345, 1 << 20, MaxID - 1, MaxID} {
		code, err := e.Encode(id)
		if err != nil {
			t.Fatalf("Encode(%d): %v", id, err)
		}
		if len(code) != CodeLen {
			t.Fatalf("Encode(%d) = %q, want length %d", id, code, CodeLen)
		}
		got, err := e.Decode(code)
		if err != nil || got != id {
			t.Fatalf("Decode(%q) = %d, %v; want %d", code, got, err, id)
		}
	}
}

func TestSequentialIDsAreUnique(t *testing.T) {
	e := NewEncoder("test-secret-0123456789")
	const n = 1_000_000
	seen := make(map[string]struct{}, n)
	for id := uint64(1); id <= n; id++ {
		code, err := e.Encode(id)
		if err != nil {
			t.Fatal(err)
		}
		if _, dup := seen[code]; dup {
			t.Fatalf("duplicate code %q at id %d", code, id)
		}
		seen[code] = struct{}{}
	}
}

func TestCodesAreNotSequential(t *testing.T) {
	e := NewEncoder("test-secret-0123456789")
	a, _ := e.Encode(1000)
	b, _ := e.Encode(1001)
	if a[:5] == b[:5] {
		t.Fatalf("adjacent ids produced similar codes %q, %q", a, b)
	}
}

func TestSecretChangesCodes(t *testing.T) {
	a, _ := NewEncoder("secret-a-0123456789").Encode(42)
	b, _ := NewEncoder("secret-b-0123456789").Encode(42)
	if a == b {
		t.Fatal("different secrets produced the same code")
	}
}

func TestOutOfRange(t *testing.T) {
	if _, err := NewEncoder("x").Encode(MaxID + 1); !errors.Is(err, ErrIDOutOfRange) {
		t.Fatalf("want ErrIDOutOfRange, got %v", err)
	}
}

func TestDecodeRejectsGarbage(t *testing.T) {
	e := NewEncoder("x")
	for _, c := range []string{"", "abc", "abcdefgh", "abc-efg", "zzzzzzz"} {
		if _, err := e.Decode(c); err == nil {
			t.Errorf("Decode(%q) succeeded, want error", c)
		}
	}
}
