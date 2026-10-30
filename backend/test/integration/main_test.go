//go:build integration

// Package integration runs the full API (every middleware, the handler, the
// service, and sqlc queries) against a real Postgres in a container.
// Run with: go test -tags=integration ./test/integration/...
package integration

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/burhon97/senior-kit/backend/internal/app"
	"github.com/burhon97/senior-kit/backend/internal/config"
	"github.com/burhon97/senior-kit/backend/migrations"
	"github.com/burhon97/senior-kit/packs"
)

var (
	dsn    string
	api    *httptest.Server
	fakeGH *fakeGitHub
	// logs captures every log line of the suite, to prove secrets never land there.
	logs   = &syncBuffer{}
	secret = strings.Repeat("it-", 16) // assembled so scanners do not flag a literal
)

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	ctx := context.Background()
	pg, err := tcpostgres.Run(ctx, "postgres:16-alpine",
		tcpostgres.WithDatabase("seniorkit"), tcpostgres.WithUsername("seniorkit"), tcpostgres.WithPassword("seniorkit"),
		testcontainers.WithWaitStrategy(wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(60*time.Second)),
	)
	if err != nil {
		fmt.Fprintln(os.Stderr, "start postgres:", err)
		return 1
	}
	defer func() { _ = pg.Terminate(context.WithoutCancel(ctx)) }()
	if dsn, err = pg.ConnectionString(ctx, "sslmode=disable"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if err := migrate(ctx, "up"); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		return 1
	}

	pool, err := app.OpenPool(ctx, dsn)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer pool.Close()

	fakeGH = newFakeGitHub()
	defer fakeGH.srv.Close()
	cfg := config.Config{
		Env: "test", DatabaseURL: dsn, JWTSecret: []byte(secret),
		PublicURL: "http://localhost:8080", FrontendURL: "https://app.example.test",
		CORSOrigins: []string{"https://app.example.test"}, GitHubClientID: "gh-client", GitHubClientSecret: "gh-secret",
		RateLimitIP: 100_000, RateLimitAPIKey: 100_000, RateLimitAuth: 100_000,
	}
	log := slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	ep := fakeGH.endpoints()
	a, err := app.New(ctx, cfg, pool, log, app.Options{GitHub: &ep, Packs: packs.FS})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	// TLS, because the session cookies are Secure and the client would not send them over http.
	api = httptest.NewTLSServer(a.Handler)
	defer api.Close()
	return m.Run()
}

func migrate(ctx context.Context, dir string) error {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		return err
	}
	switch dir {
	case "up":
		_, err = p.Up(ctx)
	case "down-all":
		_, err = p.DownTo(ctx, 0)
	}
	return err
}

func newPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// client is a browser-like client: it keeps cookies and never follows redirects.
type client struct {
	t     *testing.T
	http  *http.Client
	token string // Authorization bearer
}

func newClient(t *testing.T) *client {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	return &client{t: t, http: &http.Client{Jar: jar, Transport: api.Client().Transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

type resp struct {
	*http.Response
	body []byte
}

func (r resp) json(t *testing.T, v any) {
	t.Helper()
	if err := json.Unmarshal(r.body, v); err != nil {
		t.Fatalf("decode %s: %v\n%s", r.Request.URL.Path, err, r.body)
	}
}

func (c *client) do(method, path string, body any, hdr ...string) resp {
	c.t.Helper()
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		rd = strings.NewReader(b)
	case []byte:
		rd = bytes.NewReader(b)
	default:
		data, _ := json.Marshal(b)
		rd = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, api.URL+path, rd)
	if err != nil {
		c.t.Fatal(err)
	}
	if rd != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	return resp{res, data}
}

func (c *client) expect(want int, method, path string, body any, hdr ...string) resp {
	c.t.Helper()
	r := c.do(method, path, body, hdr...)
	if r.StatusCode != want {
		c.t.Fatalf("%s %s: status %d, want %d\n%s", method, path, r.StatusCode, want, r.body)
	}
	return r
}

var seq struct {
	mu sync.Mutex
	n  int
}

func uniqueEmail() string {
	seq.mu.Lock()
	defer seq.mu.Unlock()
	seq.n++
	return fmt.Sprintf("user%d-%d@example.test", seq.n, time.Now().UnixNano())
}

const password = "correct horse battery staple"

type session struct {
	AccessToken string `json:"accessToken"`
	ExpiresIn   int    `json:"expiresIn"`
	User        struct {
		ID    string `json:"id"`
		Email string `json:"email"`
	} `json:"user"`
}

// signUp registers a fresh user and returns a client signed in as them.
func signUp(t *testing.T) (*client, session) {
	t.Helper()
	c := newClient(t)
	var s session
	c.expect(http.StatusCreated, "POST", "/v1/auth/register", map[string]string{"email": uniqueEmail(), "password": password}).json(t, &s)
	c.token = s.AccessToken
	return c, s
}

// apiKey creates a CLI key for c and returns a client authenticated with it.
func apiKey(t *testing.T, c *client) (*client, string, string) {
	t.Helper()
	var k struct {
		ID  string `json:"id"`
		Key string `json:"key"`
	}
	c.expect(http.StatusCreated, "POST", "/v1/api-keys", map[string]string{"name": "laptop"}).json(t, &k)
	cli := newClient(t)
	cli.token = k.Key
	return cli, k.Key, k.ID
}
