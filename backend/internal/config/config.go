// Package config loads and validates backend configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"
)

// Config is the validated backend configuration.
type Config struct {
	Env             string
	HTTPAddr        string
	LogLevel        slog.Level
	DatabaseURL     string
	CORSOrigins     []string
	ShutdownTimeout time.Duration

	// JWTSecret signs access tokens (and the OAuth state cookie): >= 32 bytes.
	JWTSecret []byte
	// PublicURL is this API's external base URL (GitHub redirects back to it).
	PublicURL string
	// FrontendURL is the dashboard, where sign-in flows end.
	FrontendURL string
	// GitHub OAuth app; GitHub sign-in is disabled when empty.
	GitHubClientID     string
	GitHubClientSecret string
	// Requests per minute per client IP, and per API key on upload routes.
	RateLimitIP     int
	RateLimitAPIKey int
}

// GitHubEnabled reports whether GitHub sign-in is configured.
func (c Config) GitHubEnabled() bool { return c.GitHubClientID != "" }

// Load reads configuration through getenv (os.Getenv in production) and
// returns every validation problem at once so misconfiguration fails fast.
func Load(getenv func(string) string) (Config, error) {
	var errs []error
	get := func(key, def string) string {
		if v := strings.TrimSpace(getenv(key)); v != "" {
			return v
		}
		return def
	}
	required := func(key string) string {
		v := get(key, "")
		if v == "" {
			errs = append(errs, fmt.Errorf("%s is required", key))
		}
		return v
	}

	cfg := Config{
		Env:         get("APP_ENV", "development"),
		HTTPAddr:    get("HTTP_ADDR", ":8080"),
		DatabaseURL: required("DATABASE_URL"),
	}

	cfg.JWTSecret = []byte(required("JWT_SECRET"))
	if n := len(cfg.JWTSecret); n > 0 && n < 32 {
		errs = append(errs, errors.New("JWT_SECRET must be at least 32 bytes (generate one with: openssl rand -base64 48)"))
	}
	cfg.PublicURL = strings.TrimRight(get("PUBLIC_URL", "http://localhost:8080"), "/")
	cfg.FrontendURL = strings.TrimRight(get("FRONTEND_URL", "http://localhost:5173"), "/")
	for key, u := range map[string]string{"PUBLIC_URL": cfg.PublicURL, "FRONTEND_URL": cfg.FrontendURL} {
		if !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://localhost") && !strings.HasPrefix(u, "http://127.0.0.1") {
			errs = append(errs, fmt.Errorf("%s must be https (http only for localhost)", key))
		}
	}
	cfg.GitHubClientID, cfg.GitHubClientSecret = get("GITHUB_CLIENT_ID", ""), get("GITHUB_CLIENT_SECRET", "")
	if (cfg.GitHubClientID == "") != (cfg.GitHubClientSecret == "") {
		errs = append(errs, errors.New("set both GITHUB_CLIENT_ID and GITHUB_CLIENT_SECRET, or neither"))
	}
	cfg.RateLimitIP = positiveInt(get("RATE_LIMIT_IP_PER_MIN", "120"), "RATE_LIMIT_IP_PER_MIN", &errs)
	cfg.RateLimitAPIKey = positiveInt(get("RATE_LIMIT_API_KEY_PER_MIN", "30"), "RATE_LIMIT_API_KEY_PER_MIN", &errs)

	if err := cfg.LogLevel.UnmarshalText([]byte(get("LOG_LEVEL", "info"))); err != nil {
		errs = append(errs, fmt.Errorf("LOG_LEVEL: %w", err))
	}

	timeout, err := time.ParseDuration(get("SHUTDOWN_TIMEOUT", "10s"))
	switch {
	case err != nil:
		errs = append(errs, fmt.Errorf("SHUTDOWN_TIMEOUT: %w", err))
	case timeout <= 0:
		errs = append(errs, errors.New("SHUTDOWN_TIMEOUT must be positive"))
	}
	cfg.ShutdownTimeout = timeout

	for _, o := range strings.Split(get("CORS_ALLOWED_ORIGINS", ""), ",") {
		if o = strings.TrimSpace(o); o == "" {
			continue
		}
		if o == "*" {
			errs = append(errs, errors.New("CORS_ALLOWED_ORIGINS must list explicit origins, not *"))
			continue
		}
		cfg.CORSOrigins = append(cfg.CORSOrigins, o)
	}

	switch cfg.Env {
	case "development", "test", "production":
	default:
		errs = append(errs, fmt.Errorf("APP_ENV %q must be development, test, or production", cfg.Env))
	}

	if err := errors.Join(errs...); err != nil {
		return Config{}, fmt.Errorf("invalid configuration: %w", err)
	}
	return cfg, nil
}

func positiveInt(v, key string, errs *[]error) int {
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		*errs = append(*errs, fmt.Errorf("%s must be a positive integer", key))
	}
	return n
}
