// Command api runs the SeniorKit backend HTTP API.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/burhon97/senior-kit/backend/internal/app"
	"github.com/burhon97/senior-kit/backend/internal/config"
	"github.com/burhon97/senior-kit/backend/internal/server"
	"github.com/burhon97/senior-kit/packs"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := app.OpenPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	// Publish the packs compiled into this build; idempotent across restarts.
	a, err := app.New(ctx, cfg, pool, logger, app.Options{Packs: packs.FS})
	if err != nil {
		return err
	}

	srv := server.New(cfg.HTTPAddr, a.Handler, logger)
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", cfg.HTTPAddr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", cfg.HTTPAddr, err)
	}
	return server.Run(ctx, srv, ln, a.Health, cfg.ShutdownTimeout, logger)
}
