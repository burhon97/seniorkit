//go:build integration

package integration

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func cookie(t *testing.T, r resp, name string) *http.Cookie {
	t.Helper()
	for _, c := range r.Cookies() {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("no %s cookie in %v", name, r.Header.Values("Set-Cookie"))
	return nil
}

func TestRegisterLoginAndMe(t *testing.T) {
	email := uniqueEmail()
	c := newClient(t)
	r := c.expect(http.StatusCreated, "POST", "/v1/auth/register", map[string]string{"email": strings.ToUpper(email), "password": password})
	var s session
	r.json(t, &s)
	if s.ExpiresIn != 900 || s.User.Email != email || s.AccessToken == "" {
		t.Fatalf("session %+v", s)
	}
	rc := cookie(t, r, "seniorkit_refresh")
	if !rc.HttpOnly || !rc.Secure || rc.SameSite != http.SameSiteStrictMode || rc.Path != "/v1/auth" {
		t.Fatalf("refresh cookie attributes: %+v", rc)
	}
	if strings.Contains(string(r.body), rc.Value) {
		t.Fatal("refresh token leaked into the response body")
	}

	c.expect(http.StatusConflict, "POST", "/v1/auth/register", map[string]string{"email": email, "password": password})
	c.expect(http.StatusOK, "POST", "/v1/auth/login", map[string]string{"email": email, "password": password})

	c.token = s.AccessToken
	var me struct{ Email string }
	c.expect(http.StatusOK, "GET", "/v1/me", nil).json(t, &me)
	if me.Email != email {
		t.Fatalf("me %+v", me)
	}
}

func TestLoginFailuresLookAlike(t *testing.T) {
	_, s := signUp(t)
	c := newClient(t)
	timeIt := func(email string) (resp, time.Duration) {
		start := time.Now()
		r := c.expect(http.StatusUnauthorized, "POST", "/v1/auth/login", map[string]string{"email": email, "password": "wrong password!!"})
		return r, time.Since(start)
	}
	wrongPw, d1 := timeIt(s.User.Email)
	unknown, d2 := timeIt(uniqueEmail())
	strip := func(b []byte) string { return regexpInstance.ReplaceAllString(string(b), "") }
	if strip(wrongPw.body) != strip(unknown.body) {
		t.Fatalf("responses differ:\n%s\n%s", wrongPw.body, unknown.body)
	}
	// Both paths run one argon2id verification; allow generous jitter.
	ratio := float64(max(d1, d2)) / float64(min(d1, d2))
	if ratio > 3 {
		t.Fatalf("timing differs: wrong password %s, unknown email %s", d1, d2)
	}
}

func TestValidationRejectsBadInput(t *testing.T) {
	c := newClient(t)
	for name, body := range map[string]string{
		"short password": `{"email": "a@example.test", "password": "short"}`,
		"bad email":      `{"email": "not-an-email", "password": "long enough password"}`,
		"unknown field":  `{"email": "a@example.test", "password": "long enough password", "admin": true}`,
		"not json":       `{"email":`,
	} {
		t.Run(name, func(t *testing.T) {
			r := c.expect(http.StatusBadRequest, "POST", "/v1/auth/register", body)
			if r.Header.Get("Content-Type") != "application/problem+json" {
				t.Fatalf("content type %q", r.Header.Get("Content-Type"))
			}
			if strings.Contains(string(r.body), "short") && name == "short password" && strings.Contains(string(r.body), `"short"`) {
				t.Fatal("submitted password echoed in the error")
			}
		})
	}
}

func TestRefreshRotationAndReuseDetection(t *testing.T) {
	c, _ := signUp(t)
	first := c.expect(http.StatusOK, "POST", "/v1/auth/refresh", nil)
	stolen := cookie(t, first, "seniorkit_refresh") // the token an attacker copied
	second := c.expect(http.StatusOK, "POST", "/v1/auth/refresh", nil)
	if cookie(t, second, "seniorkit_refresh").Value == stolen.Value {
		t.Fatal("refresh token did not rotate")
	}

	// The attacker replays the already-used token: rejected, and the whole
	// family (including the legitimate client's current token) is revoked.
	attacker := newClient(t)
	u, _ := url.Parse(api.URL + "/v1/auth")
	attacker.http.Jar.SetCookies(u, []*http.Cookie{{Name: "seniorkit_refresh", Value: stolen.Value, Path: "/v1/auth"}})
	attacker.expect(http.StatusUnauthorized, "POST", "/v1/auth/refresh", nil)
	c.expect(http.StatusUnauthorized, "POST", "/v1/auth/refresh", nil)
	if !strings.Contains(logs.String(), "refresh token reuse detected") {
		t.Fatal("reuse not logged")
	}
}

func TestLogoutRevokesSession(t *testing.T) {
	c, _ := signUp(t)
	r := c.expect(http.StatusNoContent, "POST", "/v1/auth/logout", nil)
	if cookie(t, r, "seniorkit_refresh").MaxAge >= 0 {
		t.Fatal("logout did not clear the cookie")
	}
	c.expect(http.StatusUnauthorized, "POST", "/v1/auth/refresh", nil)
	newClient(t).expect(http.StatusNoContent, "POST", "/v1/auth/logout", nil) // no cookie: still fine
}

func TestAccessTokenChecks(t *testing.T) {
	c, s := signUp(t)
	parts := strings.Split(s.AccessToken, ".")
	none := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`)) + "." + parts[1] + "."
	for name, tok := range map[string]string{
		"tampered":  parts[0] + "." + parts[1] + "x." + parts[2],
		"alg none":  none,
		"garbage":   "abc",
		"wrong key": strings.Join([]string{"eyJhbGciOiJIUzI1NiJ9", "eyJpc3MiOiJzZW5pb3JraXQiLCJzdWIiOiIwMDAwIiwiZXhwIjo0MTAyNDQ0ODAwfQ", "c2lnbmF0dXJl"}, "."),
	} {
		t.Run(name, func(t *testing.T) {
			bad := newClient(t)
			bad.token = tok
			bad.expect(http.StatusUnauthorized, "GET", "/v1/me", nil)
		})
	}
	c.token = ""
	c.expect(http.StatusUnauthorized, "GET", "/v1/me", nil)
}

func TestGitHubSignIn(t *testing.T) {
	start := func(c *client) (state, challenge string) {
		r := c.expect(http.StatusFound, "GET", "/v1/auth/github/start", nil)
		loc, err := url.Parse(r.Header.Get("Location"))
		if err != nil {
			t.Fatal(err)
		}
		q := loc.Query()
		if q.Get("code_challenge_method") != "S256" || q.Get("state") == "" || q.Get("client_id") != "gh-client" {
			t.Fatalf("authorize URL %s", loc)
		}
		oc := cookie(t, r, "seniorkit_oauth")
		if !oc.HttpOnly || !oc.Secure || oc.SameSite != http.SameSiteLaxMode {
			t.Fatalf("oauth cookie %+v", oc)
		}
		return q.Get("state"), q.Get("code_challenge")
	}
	callback := func(c *client, code, state string) string {
		r := c.expect(http.StatusFound, "GET", "/v1/auth/github/callback?code="+code+"&state="+url.QueryEscape(state), nil)
		return r.Header.Get("Location")
	}

	t.Run("new user", func(t *testing.T) {
		c := newClient(t)
		state, challenge := start(c)
		fakeGH.grant("code-new", challenge, ghUser{ID: 101, Login: "octo", Email: uniqueEmail(), Verified: true})
		if loc := callback(c, "code-new", state); loc != "https://app.example.test/auth/callback" {
			t.Fatalf("redirect %s", loc)
		}
		var s session
		c.expect(http.StatusOK, "POST", "/v1/auth/refresh", nil).json(t, &s)
		// Signing in again finds the same account through the identity.
		c2 := newClient(t)
		state, challenge = start(c2)
		fakeGH.grant("code-again", challenge, ghUser{ID: 101, Login: "octo", Email: "changed@example.test", Verified: true})
		callback(c2, "code-again", state)
		var s2 session
		c2.expect(http.StatusOK, "POST", "/v1/auth/refresh", nil).json(t, &s2)
		if s2.User.ID != s.User.ID {
			t.Fatal("second GitHub sign-in created another account")
		}
	})

	t.Run("state mismatch", func(t *testing.T) {
		c := newClient(t)
		_, challenge := start(c)
		fakeGH.grant("code-csrf", challenge, ghUser{ID: 102, Email: uniqueEmail(), Verified: true})
		if loc := callback(c, "code-csrf", "attacker-state"); !strings.HasSuffix(loc, "/login?error=invalid_state") {
			t.Fatalf("redirect %s", loc)
		}
	})

	t.Run("no cookie", func(t *testing.T) {
		if loc := callback(newClient(t), "x", "y"); !strings.HasSuffix(loc, "error=invalid_state") {
			t.Fatalf("redirect %s", loc)
		}
	})

	t.Run("wrong verifier", func(t *testing.T) {
		c := newClient(t)
		state, _ := start(c)
		fakeGH.grant("code-pkce", "not-the-challenge", ghUser{ID: 103, Email: uniqueEmail(), Verified: true})
		if loc := callback(c, "code-pkce", state); !strings.HasSuffix(loc, "error=github_failed") {
			t.Fatalf("redirect %s", loc)
		}
	})

	t.Run("email belongs to a password account", func(t *testing.T) {
		_, s := signUp(t)
		c := newClient(t)
		state, challenge := start(c)
		fakeGH.grant("code-collide", challenge, ghUser{ID: 104, Email: s.User.Email, Verified: true})
		if loc := callback(c, "code-collide", state); !strings.HasSuffix(loc, "error=account_exists") {
			t.Fatalf("redirect %s", loc)
		}
	})

	t.Run("unverified email", func(t *testing.T) {
		c := newClient(t)
		state, challenge := start(c)
		fakeGH.grant("code-unverified", challenge, ghUser{ID: 105, Email: uniqueEmail(), Verified: false})
		if loc := callback(c, "code-unverified", state); !strings.HasSuffix(loc, "error=github_failed") {
			t.Fatalf("redirect %s", loc)
		}
	})
}

func TestMigrationsRoundTrip(t *testing.T) {
	// Down to zero and back up on the shared database would break the other
	// tests, so this uses a scratch database on the same server.
	pool := newPool(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, "CREATE DATABASE migrate_roundtrip"); err != nil {
		t.Fatal(err)
	}
	orig := dsn
	dsn = strings.Replace(orig, "/seniorkit?", "/migrate_roundtrip?", 1)
	defer func() { dsn = orig }()
	for _, step := range []string{"up", "down-all", "up"} {
		if err := migrate(ctx, step); err != nil {
			t.Fatalf("%s: %v", step, err)
		}
	}
}
