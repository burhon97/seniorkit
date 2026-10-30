//go:build integration

package integration

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"

	"github.com/burhon97/senior-kit/backend/internal/github"
)

// fakeGitHub implements the OAuth token exchange (checking the PKCE
// verifier against the challenge) and the user endpoints.
type fakeGitHub struct {
	srv   *httptest.Server
	mu    sync.Mutex
	codes map[string]ghGrant // code -> grant
	users map[string]ghUser  // access token -> user
}

type ghGrant struct {
	challenge string
	user      ghUser
}

type ghUser struct {
	ID       int64
	Login    string
	Email    string
	Verified bool
}

func newFakeGitHub() *fakeGitHub {
	f := &fakeGitHub{codes: map[string]ghGrant{}, users: map[string]ghUser{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /login/oauth/access_token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		f.mu.Lock()
		g, ok := f.codes[r.Form.Get("code")]
		delete(f.codes, r.Form.Get("code"))
		f.mu.Unlock()
		sum := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
		if !ok || r.Form.Get("client_secret") != "gh-secret" || base64.RawURLEncoding.EncodeToString(sum[:]) != g.challenge {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "bad_verification_code"})
			return
		}
		tok := "gho_" + r.Form.Get("code")
		f.mu.Lock()
		f.users[tok] = g.user
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"access_token": tok, "token_type": "bearer"})
	})
	user := func(r *http.Request) (ghUser, bool) {
		f.mu.Lock()
		defer f.mu.Unlock()
		u, ok := f.users[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
		return u, ok
	}
	mux.HandleFunc("GET /user", func(w http.ResponseWriter, r *http.Request) {
		u, ok := user(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": u.ID, "login": u.Login})
	})
	mux.HandleFunc("GET /user/emails", func(w http.ResponseWriter, r *http.Request) {
		u, ok := user(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"email": "secondary-" + u.Email, "primary": false, "verified": true},
			{"email": u.Email, "primary": true, "verified": u.Verified},
		})
	})
	f.srv = httptest.NewServer(mux)
	return f
}

func (f *fakeGitHub) endpoints() github.Endpoints {
	return github.Endpoints{AuthURL: f.srv.URL + "/login/oauth/authorize", TokenURL: f.srv.URL + "/login/oauth/access_token", APIURL: f.srv.URL}
}

// grant simulates the user approving the app: code is valid for challenge.
func (f *fakeGitHub) grant(code, challenge string, u ghUser) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.codes[code] = ghGrant{challenge: challenge, user: u}
}
