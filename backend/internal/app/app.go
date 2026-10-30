// Package app assembles the HTTP application from its parts, so the binary
// and the integration tests run exactly the same middleware chain.
package app

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/burhon97/senior-kit/backend/internal/auth"
	"github.com/burhon97/senior-kit/backend/internal/config"
	"github.com/burhon97/senior-kit/backend/internal/github"
	"github.com/burhon97/senior-kit/backend/internal/handler"
	"github.com/burhon97/senior-kit/backend/internal/server"
	"github.com/burhon97/senior-kit/backend/internal/service"
)

// MaxBodyBytes caps every request body.
const MaxBodyBytes = 1 << 20

// Options are test seams.
type Options struct {
	// GitHub overrides GitHub's endpoints (a fake server in tests).
	GitHub *github.Endpoints
	// Packs is the pack filesystem to publish; nil skips seeding.
	Packs fs.FS
}

// App is the assembled application.
type App struct {
	Handler http.Handler
	Health  *server.Health
	Service *service.Service
}

// New builds the application on an open pool.
func New(ctx context.Context, cfg config.Config, pool *pgxpool.Pool, log *slog.Logger, opts Options) (*App, error) {
	tokens, err := auth.NewTokens(cfg.JWTSecret, nil)
	if err != nil {
		return nil, err
	}
	svc := service.New(pool, tokens, log)
	if opts.Packs != nil {
		n, err := svc.SeedPacks(ctx, opts.Packs)
		if err != nil {
			return nil, fmt.Errorf("seed packs: %w", err)
		}
		log.InfoContext(ctx, "packs published", "count", n)
	}

	hcfg := handler.Config{FrontendURL: cfg.FrontendURL, StateKey: cfg.JWTSecret, APIKeyLimiter: server.NewLimiter(cfg.RateLimitAPIKey)}
	if cfg.GitHubEnabled() {
		ep := github.DefaultEndpoints
		if opts.GitHub != nil {
			ep = *opts.GitHub
		}
		hcfg.GitHub = github.New(cfg.GitHubClientID, cfg.GitHubClientSecret, cfg.PublicURL+"/v1/auth/github/callback", ep)
	}
	api, err := handler.New(svc, hcfg, log)
	if err != nil {
		return nil, err
	}

	health := &server.Health{Ready: svc.Ping}
	mux := http.NewServeMux()
	health.Routes(mux)
	mux.Handle("/v1/", api)

	root := server.Chain(mux,
		server.WithRequestID(),
		server.RealIP(cfg.TrustedProxies),
		server.Recover(log),
		server.AccessLog(log),
		server.SecurityHeaders(),
		server.CORS(cfg.CORSOrigins),
		server.MaxBody(MaxBodyBytes),
		server.RateLimitIP(server.NewLimiter(cfg.RateLimitIP)),
		server.RateLimitRoutes(server.NewLimiter(cfg.RateLimitAuth), "POST /v1/auth/login", "POST /v1/auth/register"),
	)
	return &App{Handler: root, Health: health, Service: svc}, nil
}

// OpenPool connects with bounded resources: queries inherit the request
// context, and statements are cut off server-side after 10 s.
func OpenPool(ctx context.Context, url string) (*pgxpool.Pool, error) {
	pc, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	pc.MaxConns = 20
	pc.MaxConnIdleTime = 5 * time.Minute
	pc.MaxConnLifetime = time.Hour // rotate, so failovers and credential changes take effect
	pc.MaxConnLifetimeJitter = 5 * time.Minute
	pc.ConnConfig.RuntimeParams["statement_timeout"] = "10000"
	pc.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = "15000"
	pool, err := pgxpool.NewWithConfig(ctx, pc)
	if err != nil {
		return nil, fmt.Errorf("connect database: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return pool, nil
}
