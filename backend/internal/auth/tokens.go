package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// AccessTTL is the lifetime of an access token.
const AccessTTL = 15 * time.Minute

// RefreshTTL is the lifetime of a refresh token (each use rotates it).
const RefreshTTL = 30 * 24 * time.Hour

const issuer = "seniorkit"

// Tokens issues and verifies HS256 access tokens.
type Tokens struct {
	key []byte
	now func() time.Time
}

// NewTokens returns a token issuer. The key must be at least 32 bytes.
func NewTokens(key []byte, now func() time.Time) (*Tokens, error) {
	if len(key) < 32 {
		return nil, errors.New("JWT key must be at least 32 bytes")
	}
	if now == nil {
		now = time.Now
	}
	return &Tokens{key: key, now: now}, nil
}

// Issue returns a signed access token for user.
func (t *Tokens) Issue(user uuid.UUID) (string, error) {
	now := t.now()
	claims := jwt.RegisteredClaims{
		Issuer:    issuer,
		Subject:   user.String(),
		IssuedAt:  jwt.NewNumericDate(now),
		NotBefore: jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(AccessTTL)),
		ID:        uuid.NewString(),
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(t.key)
}

// Verify parses an access token and returns its user. Only HS256 is
// accepted, so "none" and algorithm-confusion tokens are rejected.
func (t *Tokens) Verify(token string) (uuid.UUID, error) {
	var claims jwt.RegisteredClaims
	_, err := jwt.ParseWithClaims(token, &claims, func(*jwt.Token) (any, error) { return t.key, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(issuer),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(t.now),
	)
	if err != nil {
		return uuid.Nil, fmt.Errorf("%w: %w", ErrMismatch, err)
	}
	return uuid.Parse(claims.Subject)
}

// RandomToken returns n random bytes, URL-safe base64 encoded.
func RandomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// HashToken is the stored form of an opaque token or API key.
func HashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// APIKeyPrefix starts every CLI API key, so leaked keys are recognizable
// (and match SeniorKit's own secret scanner).
const APIKeyPrefix = "sk_live_"

const base62 = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

// NewAPIKey returns a key (sk_live_ + 43 base62 chars, ~256 bits) and its
// display prefix.
func NewAPIKey() (key, prefix string, err error) {
	var b strings.Builder
	b.WriteString(APIKeyPrefix)
	buf := make([]byte, 64)
	for b.Len() < len(APIKeyPrefix)+43 {
		if _, err := rand.Read(buf); err != nil {
			return "", "", err
		}
		for _, c := range buf {
			// Rejection sampling keeps the alphabet uniform.
			if c < 248 && b.Len() < len(APIKeyPrefix)+43 {
				b.WriteByte(base62[int(c)%62])
			}
		}
	}
	key = b.String()
	return key, key[:len(APIKeyPrefix)+4], nil
}

// IsAPIKey reports whether a bearer credential is an API key, not a JWT.
func IsAPIKey(s string) bool { return strings.HasPrefix(s, APIKeyPrefix) }
