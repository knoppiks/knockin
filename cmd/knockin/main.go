// Command knockin tells a reverse proxy whether a request can pass.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/knoppiks/knockin/internal/admission"
	"github.com/knoppiks/knockin/internal/check"
	"github.com/knoppiks/knockin/internal/config"
	"github.com/knoppiks/knockin/internal/ntfy"
	"github.com/knoppiks/knockin/internal/provider"
	"github.com/knoppiks/knockin/internal/server"
	"github.com/knoppiks/knockin/internal/signin"
	"github.com/knoppiks/knockin/internal/sqlite"
)

const (
	// Long enough for the previous instance to stop during an update.
	lockTimeout = 5 * time.Second
	// The server stops within 8 seconds, and Docker kills a container after 10.
	flushTimeout = time.Second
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

func run(ctx context.Context, getenv func(string) string, logger *slog.Logger, level *slog.LevelVar) (err error) {
	settings, err := config.Load(getenv)
	if err != nil {
		return err
	}
	level.Set(settings.LogLevel)
	store, err := sqlite.Open(ctx, settings.DB, lockTimeout)
	if err != nil {
		return fmt.Errorf("KNOCKIN_DB: %w", err)
	}
	defer func() { err = errors.Join(err, store.Close()) }()
	admissions, err := admission.Open(ctx, store, settings.Admissions, time.Now, logger)
	if err != nil {
		return fmt.Errorf("KNOCKIN_DB: %w", err)
	}
	listener, err := new(net.ListenConfig).Listen(ctx, "tcp", settings.Listen)
	if err != nil {
		return fmt.Errorf("KNOCKIN_LISTEN: %w", err)
	}
	logger.Info("knockin started", "version", version, "listen", listener.Addr().String(),
		"trusted_proxies", len(settings.TrustedProxies), "static_ranges", len(settings.Static))
	for _, warning := range settings.Warnings() {
		logger.Warn(warning)
	}
	notify, closeNotifier := newNotifier(settings.Ntfy, logger)
	handler := newHandler(settings, admissions, notify, logger)
	if err := serve(ctx, server.New(handler, logger), listener, admissions, closeNotifier); err != nil {
		return err
	}
	logger.Info("knockin stopped")
	return nil
}

// newNotifier returns functions that do nothing if notifications are off.
func newNotifier(settings *ntfy.Config, logger *slog.Logger) (notify func(string), closeNotifier func(context.Context)) {
	if settings == nil {
		return func(string) {}, func(context.Context) {}
	}
	notifier := ntfy.New(*settings, logger)
	return notifier.Send, notifier.Close
}

func newHandler(settings config.Config, admissions *admission.Admissions, notify func(string), logger *slog.Logger) http.Handler {
	if settings.SignIn == nil {
		logger.Info("the sign-in is off: only KNOCKIN_STATIC gives access")
		return server.NewHandler(check.NewHandler(settings.TrustedProxies, settings.Static, admissions, "", logger), nil)
	}
	pages := signin.NewHandler(signin.Config{
		URL:            settings.SignIn.URL,
		Domain:         settings.SignIn.Domain,
		Group:          settings.SignIn.Group,
		TrustedProxies: settings.TrustedProxies,
		Static:         settings.Static,
	}, provider.New(settings.SignIn.Provider), admissions, notify, logger)
	checker := check.NewHandler(settings.TrustedProxies, settings.Static, admissions, settings.SignIn.URL.String(), logger)
	return server.NewHandler(checker, pages)
}

// serve runs the server and the writer of the admissions. The last renewals are written after
// the server completed its requests. Then the open notifications get the rest of the time.
func serve(ctx context.Context, srv *server.Server, listener net.Listener, admissions *admission.Admissions,
	closeNotifier func(context.Context),
) error {
	writerCtx, stopWriter := context.WithCancel(ctx)
	defer stopWriter()
	written := make(chan struct{})
	go func() {
		defer close(written)
		admissions.Run(writerCtx)
	}()
	serveErr := srv.Run(ctx, listener)
	stopWriter()
	<-written

	flushCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), flushTimeout)
	defer cancel()
	flushErr := admissions.Flush(flushCtx)
	closeNotifier(flushCtx)
	return errors.Join(serveErr, flushErr)
}
