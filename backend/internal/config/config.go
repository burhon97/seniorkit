// Package config loads and validates backend configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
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
	// Requests per minute per client IP, per API key on upload routes, and
	// per client IP on password sign-in and registration.
	RateLimitIP     int
	RateLimitAPIKey int
	RateLimitAuth   int
	// TrustedProxies are the load balancers whose X-Forwarded-For is
	// believed. Empty: the TCP peer is the client.
	TrustedProxies []netip.Prefix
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
	cfg.RateLimitAuth = positiveInt(get("RATE_LIMIT_AUTH_PER_MIN", "10"), "RATE_LIMIT_AUTH_PER_MIN", &errs)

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

	for _, v := range strings.Split(get("TRUSTED_PROXIES", ""), ",") {
		if v = strings.TrimSpace(v); v == "" {
			continue
		}
		p, err := netip.ParsePrefix(v)
		if a, aerr := netip.ParseAddr(v); err != nil && aerr == nil {
			p, err = netip.PrefixFrom(a, a.BitLen()), nil // a single address
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("TRUSTED_PROXIES: %q is not an IP or CIDR", v))
			continue
		}
		cfg.TrustedProxies = append(cfg.TrustedProxies, p.Masked())
	}

	switch cfg.Env {
	case "production":
		// The development defaults point at localhost; production must say
		// where it runs and which origin may call it.
		for key, u := range map[string]string{"PUBLIC_URL": cfg.PublicURL, "FRONTEND_URL": cfg.FrontendURL} {
			if !strings.HasPrefix(u, "https://") {
				errs = append(errs, fmt.Errorf("%s must be set to an https URL in production", key))
			}
		}
		if len(cfg.CORSOrigins) == 0 {
			errs = append(errs, errors.New("CORS_ALLOWED_ORIGINS is required in production (the dashboard origin)"))
		}
	case "development", "test":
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
