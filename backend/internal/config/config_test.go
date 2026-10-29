package config

import (
	"log/slog"
	"strings"
	"testing"
	"time"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(env(map[string]string{"DATABASE_URL": "postgres://x"}))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.HTTPAddr != ":8080" || cfg.LogLevel != slog.LevelInfo || cfg.ShutdownTimeout != 10*time.Second {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}

func TestLoadErrors(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		wantErr []string
	}{
		{"missing database url", map[string]string{}, []string{"DATABASE_URL is required"}},
		{"bad log level", map[string]string{"DATABASE_URL": "x", "LOG_LEVEL": "loud"}, []string{"LOG_LEVEL"}},
		{"bad timeout", map[string]string{"DATABASE_URL": "x", "SHUTDOWN_TIMEOUT": "-1s"}, []string{"SHUTDOWN_TIMEOUT must be positive"}},
		{"wildcard cors", map[string]string{"DATABASE_URL": "x", "CORS_ALLOWED_ORIGINS": "*"}, []string{"not *"}},
		{"bad env", map[string]string{"DATABASE_URL": "x", "APP_ENV": "staging"}, []string{"APP_ENV"}},
		{
			"reports every problem",
			map[string]string{"LOG_LEVEL": "loud", "SHUTDOWN_TIMEOUT": "soon"},
			[]string{"DATABASE_URL", "LOG_LEVEL", "SHUTDOWN_TIMEOUT"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(env(tt.env))
			if err == nil {
				t.Fatal("expected error")
			}
			for _, want := range tt.wantErr {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not mention %q", err, want)
				}
			}
		})
	}
}

func TestLoadCORSOrigins(t *testing.T) {
	cfg, err := Load(env(map[string]string{
		"DATABASE_URL":         "x",
		"CORS_ALLOWED_ORIGINS": " http://a.test , ,http://b.test",
	}))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(cfg.CORSOrigins) != 2 || cfg.CORSOrigins[0] != "http://a.test" || cfg.CORSOrigins[1] != "http://b.test" {
		t.Fatalf("got %v", cfg.CORSOrigins)
	}
}
