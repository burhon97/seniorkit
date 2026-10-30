// Package github signs users in with GitHub OAuth (authorization code with
// state and PKCE) and reads their verified primary email.
package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"golang.org/x/oauth2"
)

// Endpoints are GitHub's URLs; tests point them at a fake server.
type Endpoints struct {
	AuthURL  string
	TokenURL string
	APIURL   string
}

// DefaultEndpoints are github.com's.
var DefaultEndpoints = Endpoints{ //nolint:gosec // G101: public OAuth URLs, not credentials
	AuthURL:  "https://github.com/login/oauth/authorize",
	TokenURL: "https://github.com/login/oauth/access_token",
	APIURL:   "https://api.github.com",
}

// Client is a GitHub OAuth app.
type Client struct {
	cfg  oauth2.Config
	api  string
	http *http.Client
}

// New returns a client for the OAuth app.
func New(clientID, clientSecret, redirectURL string, ep Endpoints) *Client {
	return &Client{
		cfg: oauth2.Config{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			RedirectURL:  redirectURL,
			Scopes:       []string{"read:user", "user:email"},
			Endpoint:     oauth2.Endpoint{AuthURL: ep.AuthURL, TokenURL: ep.TokenURL, AuthStyle: oauth2.AuthStyleInParams},
		},
		api:  strings.TrimRight(ep.APIURL, "/"),
		http: &http.Client{Timeout: 10 * time.Second},
	}
}

// AuthCodeURL is where to send the browser; verifier stays server-side.
func (c *Client) AuthCodeURL(state, verifier string) string {
	return c.cfg.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier))
}

// User is the GitHub account behind a code.
type User struct {
	ID    int64
	Login string
	Email string // primary and verified
}

// ErrNoVerifiedEmail means the GitHub account has no verified primary email.
var ErrNoVerifiedEmail = errors.New("GitHub account has no verified primary email")

// Exchange trades the code for a token and returns the user.
func (c *Client) Exchange(ctx context.Context, code, verifier string) (User, error) {
	ctx = context.WithValue(ctx, oauth2.HTTPClient, c.http)
	tok, err := c.cfg.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return User{}, fmt.Errorf("exchange code: %w", err)
	}
	var u struct {
		ID    int64  `json:"id"`
		Login string `json:"login"`
	}
	if err := c.get(ctx, tok.AccessToken, "/user", &u); err != nil {
		return User{}, err
	}
	var emails []struct {
		Email    string `json:"email"`
		Primary  bool   `json:"primary"`
		Verified bool   `json:"verified"`
	}
	if err := c.get(ctx, tok.AccessToken, "/user/emails", &emails); err != nil {
		return User{}, err
	}
	for _, e := range emails {
		if e.Primary && e.Verified {
			return User{ID: u.ID, Login: u.Login, Email: e.Email}, nil
		}
	}
	return User{}, ErrNoVerifiedEmail
}

func (c *Client) get(ctx context.Context, token, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.api+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("github %s: %w", path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
		return fmt.Errorf("github %s: status %d", path, resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(out)
}
