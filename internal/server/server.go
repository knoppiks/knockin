// Package server serves knockin over HTTP and stops it gracefully.
package server

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"
)

const (
	readTimeout  = 5 * time.Second
	writeTimeout = 5 * time.Second
	// Longer than the 90 seconds of Traefik, so that the proxy closes idle connections first.
	idleTimeout = 2 * time.Minute
	// Shorter than the 10 seconds after which Docker kills a container.
	stopTimeout = 8 * time.Second
)

// NewHandler routes the requests. check answers GET /check, and pages all paths that have no
// other handler. If pages is nil, these paths do not exist.
func NewHandler(check, pages http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /check", check)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	if pages != nil {
		mux.Handle("/", pages)
	}
	return mux
}

// Server is an HTTP server with a time limit for its graceful stop.
type Server struct {
	http        *http.Server
	logger      *slog.Logger
	stopTimeout time.Duration
}

// New returns a Server for handler.
func New(handler http.Handler, logger *slog.Logger) *Server {
	return &Server{
		http: &http.Server{
			Handler:      handler,
			ReadTimeout:  readTimeout,
			WriteTimeout: writeTimeout,
			IdleTimeout:  idleTimeout,
			ErrorLog:     slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
		},
		logger:      logger,
		stopTimeout: stopTimeout,
	}
}

// Run serves on listener until ctx ends. Then it completes the open requests, but closes
// their connections after the time limit.
func (s *Server) Run(ctx context.Context, listener net.Listener) error {
	failed := make(chan error, 1)
	go func() { failed <- s.http.Serve(listener) }()
	select {
	case err := <-failed:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
		return s.stop(context.WithoutCancel(ctx))
	}
}

func (s *Server) stop(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, s.stopTimeout)
	defer cancel()
	if err := s.http.Shutdown(ctx); err != nil {
		s.logger.WarnContext(ctx, "closing connections that are still open", "error", err)
		return s.http.Close()
	}
	return nil
}
