package main

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/knoppiks/knockin/internal/admission"
	"github.com/knoppiks/knockin/internal/ntfy"
	"github.com/knoppiks/knockin/internal/server"
)

func TestServeStopsWithAHangingNtfyServer(t *testing.T) {
	t.Parallel()
	received, release := make(chan struct{}), make(chan struct{})
	hanging := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		close(received)
		<-release
	}))
	defer hanging.Close()
	defer close(release)

	logger := slog.New(slog.DiscardHandler)
	store := openStore(t, filepath.Join(t.TempDir(), "knockin.db"))
	defer func() { _ = store.Close() }()
	admissions, err := admission.Open(t.Context(), store, admission.Policy{TTL: time.Hour}, time.Now, logger)
	if err != nil {
		t.Fatal(err)
	}
	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	notify, closeNotifier := newNotifier(&ntfy.Config{URL: hanging.URL + "/topic"}, logger)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stopped := make(chan error, 1)
	go func() {
		stopped <- serve(ctx, server.New(http.NotFoundHandler(), logger), listener, admissions, closeNotifier)
	}()

	notify("message")
	<-received
	cancel()
	select {
	case err := <-stopped:
		if err != nil {
			t.Errorf("serve() = %v, want nil", err)
		}
	case <-time.After(stopLimit):
		t.Error("serve did not stop in time")
	}
}
