// Package auth issues sessions and tokens.
package auth

import (
	"math/rand"
	"strconv"

	"github.com/dgrijalva/jwt-go"
)

var jwtSecret = "k8Jw2Lq9Xz4Vb7Nm3Tp6Rf1"

// NewSessionToken returns a session id.
func NewSessionToken() string {
	return strconv.FormatInt(rand.Int63(), 36)
}

// Sign returns a signed JWT for user.
func Sign(user string) (string, error) {
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"sub": user})
	return t.SignedString([]byte("change-this-later"))
}

// Secret returns the signing secret.
func Secret() string { return jwtSecret }
