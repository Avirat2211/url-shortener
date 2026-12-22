package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestPasswordRoundTrip(t *testing.T) {
	h, ctx := NewHasher(), context.Background()
	enc, err := h.Hash(ctx, "correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(enc, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("unexpected encoding %q", enc)
	}
	if ok, err := h.Verify(ctx, "correct horse", enc); !ok || err != nil {
		t.Fatalf("right password: %v, %v", ok, err)
	}
	if ok, err := h.Verify(ctx, "wrong horse", enc); ok || err != nil {
		t.Fatalf("wrong password: %v, %v", ok, err)
	}
	if again, _ := h.Hash(ctx, "correct horse"); again == enc {
		t.Fatal("same password hashed twice gave the same string; salt is not random")
	}
}

func TestVerifyWithoutAccountIsAlwaysFalse(t *testing.T) {
	// "decoy" is the password behind the decoy hash, so it is the risky input.
	if ok, err := NewHasher().Verify(context.Background(), "decoy", ""); ok || err != nil {
		t.Fatalf("Verify = %v, %v", ok, err)
	}
}

func TestVerifyRejectsMalformedHash(t *testing.T) {
	h := NewHasher()
	for _, enc := range []string{"x", "$argon2i$v=19$m=1,t=1,p=1$YQ$YQ", "$argon2id$v=19$m=8,t=0,p=1$YQ$YQ", "$argon2id$v=19$m=8,t=1,p=1$YQ$"} {
		if ok, err := h.Verify(context.Background(), "p", enc); ok || err == nil {
			t.Errorf("Verify(%q) = %v, %v; want an error", enc, ok, err)
		}
	}
}

func TestHashStopsWaitingWhenCancelled(t *testing.T) {
	h := NewHasher()
	for range cap(h.slots) {
		h.slots <- struct{}{}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := h.Hash(ctx, "p"); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

func TestTokensAreUnique(t *testing.T) {
	a, b := NewToken(), NewToken()
	if a == b || len(a) != 43 {
		t.Fatalf("tokens %q, %q", a, b)
	}
}
