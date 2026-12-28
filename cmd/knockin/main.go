// Command knockin tells a reverse proxy whether a request can pass.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/knoppiks/knockin/internal/check"
	"github.com/knoppiks/knockin/internal/config"
	"github.com/knoppiks/knockin/internal/server"
)

// version is set at link time.
var version = "dev"

func main() {
	level := new(slog.LevelVar)
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	// After the first signal, a second one ends the process at once.
	context.AfterFunc(ctx, stop)
	if err := run(ctx, os.Getenv, logger, level); err != nil {
		logger.Error("knockin failed", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, getenv func(string) string, logger *slog.Logger, level *slog.LevelVar) error {
	settings, err := config.Load(getenv)
	if err != nil {
		return err
	}
	level.Set(settings.LogLevel)
	listener, err := new(net.ListenConfig).Listen(ctx, "tcp", settings.Listen)
	if err != nil {
		return fmt.Errorf("KNOCKIN_LISTEN: %w", err)
	}
	logger.Info("knockin started", "version", version, "listen", listener.Addr().String(),
		"trusted_proxies", len(settings.TrustedProxies), "static_ranges", len(settings.Static))
	checker := check.NewHandler(settings.TrustedProxies, settings.Static, logger)
	if err := server.New(server.NewHandler(checker), logger).Run(ctx, listener); err != nil {
		return err
	}
	logger.Info("knockin stopped")
	return nil
}
