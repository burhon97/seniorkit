package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func TestPassword(t *testing.T) {
	h, err := HashPassword(t.Context(), "correct horse battery staple")
	if err != nil || !strings.HasPrefix(h, "$argon2id$v=19$m=65536,t=3,p=2$") {
		t.Fatalf("%q %v", h, err)
	}
	if err := VerifyPassword(t.Context(), h, "correct horse battery staple"); err != nil {
		t.Fatal(err)
	}
	if err := VerifyPassword(t.Context(), h, "wrong"); !errors.Is(err, ErrMismatch) {
		t.Fatalf("got %v", err)
	}
	if h2, _ := HashPassword(t.Context(), "correct horse battery staple"); h2 == h {
		t.Fatal("salt not random")
	}
	for _, bad := range []string{"", "$2a$10$bcrypt", "$argon2id$v=1$m=1,t=1,p=1$x$y"} {
		if VerifyPassword(t.Context(), bad, "x") == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestTokens(t *testing.T) {
	if _, err := NewTokens([]byte("short"), nil); err == nil {
		t.Fatal("short key accepted")
	}
	now := time.Unix(1_800_000_000, 0)
	tk, _ := NewTokens([]byte(strings.Repeat("k", 32)), func() time.Time { return now })
	user := uuid.New()
	tok, err := tk.Issue(user)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := tk.Verify(tok); err != nil || got != user {
		t.Fatalf("%v %v", got, err)
	}
	now = now.Add(AccessTTL + time.Second)
	if _, err := tk.Verify(tok); err == nil {
		t.Fatal("expired token accepted")
	}
	other, _ := NewTokens([]byte(strings.Repeat("o", 32)), nil)
	if _, err := other.Verify(tok); err == nil {
		t.Fatal("token from another key accepted")
	}
	// HS384 with the right key: still rejected, only HS256 is allowed.
	hs384, _ := jwt.NewWithClaims(jwt.SigningMethodHS384, jwt.RegisteredClaims{Issuer: issuer, Subject: user.String(), ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour))}).SignedString([]byte(strings.Repeat("k", 32)))
	if _, err := tk.Verify(hs384); err == nil {
		t.Fatal("HS384 accepted")
	}
}

func TestAPIKey(t *testing.T) {
	seen := map[string]bool{}
	for range 200 {
		k, prefix, err := NewAPIKey()
		if err != nil || len(k) != 51 || !strings.HasPrefix(prefix, APIKeyPrefix) || !strings.HasPrefix(k, prefix) || !IsAPIKey(k) {
			t.Fatalf("%q %q %v", k, prefix, err)
		}
		if strings.Trim(k[len(APIKeyPrefix):], base62) != "" || seen[k] {
			t.Fatalf("bad or repeated key %q", k)
		}
		seen[k] = true
	}
	if IsAPIKey("eyJhbGciOi") {
		t.Fatal("JWT taken for a key")
	}
	if a, b := HashToken("x"), HashToken("x"); string(a) != string(b) || len(a) != 32 {
		t.Fatal("hash not stable")
	}
}

func TestHashSlotsBoundConcurrency(t *testing.T) {
	// Fill every slot, then a hash must wait and give up with its context.
	for range MaxConcurrentHashes {
		hashSlots <- struct{}{}
	}
	defer func() {
		for range MaxConcurrentHashes {
			<-hashSlots
		}
	}()
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := HashPassword(ctx, "correct horse battery staple"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err %v, want the context deadline", err)
	}
}
