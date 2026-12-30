package server

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRoutes(t *testing.T) {
	teapot := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})
	handler := NewHandler(teapot, nil)
	tests := []struct {
		method, path string
		want         int
	}{
		{http.MethodGet, "/check", http.StatusTeapot},
		{http.MethodPost, "/check", http.StatusMethodNotAllowed},
		{http.MethodGet, "/check/", http.StatusNotFound},
		{http.MethodGet, "/healthz", http.StatusOK},
		{http.MethodGet, "/", http.StatusNotFound},
	}
	for _, test := range tests {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(test.method, test.path, nil))
		if response.Code != test.want {
			t.Errorf("%s %s = %d, want %d", test.method, test.path, response.Code, test.want)
		}
	}
}

func TestPagesGetAllOtherPaths(t *testing.T) {
	status := func(code int) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) })
	}
	handler := NewHandler(status(http.StatusTeapot), status(http.StatusAccepted))
	for path, want := range map[string]int{
		"/check": http.StatusTeapot, "/healthz": http.StatusOK, "/": http.StatusAccepted, "/callback": http.StatusAccepted,
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != want {
			t.Errorf("GET %s = %d, want %d", path, response.Code, want)
		}
	}
}

func TestTimeoutsAreSet(t *testing.T) {
	server := New(http.NotFoundHandler(), slog.New(slog.DiscardHandler)).http
	if server.ReadTimeout == 0 || server.WriteTimeout == 0 || server.IdleTimeout == 0 {
		t.Errorf("read %v, write %v, idle %v: want all set", server.ReadTimeout, server.WriteTimeout, server.IdleTimeout)
	}
}

// blocking is a server with one request that waits for release.
type blocking struct {
	stop     context.CancelFunc
	release  chan struct{}
	stopped  chan error
	response chan error
}

func startBlocking(t *testing.T, stopTimeout time.Duration) blocking {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	b := blocking{stop: cancel, release: make(chan struct{}), stopped: make(chan error, 1), response: make(chan error, 1)}
	started := make(chan struct{})
	server := New(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		close(started)
		<-b.release
	}), slog.New(slog.DiscardHandler))
	server.stopTimeout = stopTimeout
	go func() { b.stopped <- server.Run(ctx, listener) }()
	go func() {
		response, err := http.Get("http://" + listener.Addr().String())
		if err == nil {
			_, err = io.Copy(io.Discard, response.Body)
			_ = response.Body.Close()
		}
		b.response <- err
	}()
	<-started
	return b
}

func TestRunCompletesOpenRequests(t *testing.T) {
	server := startBlocking(t, time.Minute)
	server.stop()
	select {
	case err := <-server.stopped:
		t.Fatalf("Run returned %v before the request was complete", err)
	case <-time.After(50 * time.Millisecond):
	}
	close(server.release)
	if err := <-server.response; err != nil {
		t.Errorf("request failed: %v", err)
	}
	if err := <-server.stopped; err != nil {
		t.Errorf("Run() = %v", err)
	}
}

func TestRunStopsAfterTheTimeLimit(t *testing.T) {
	server := startBlocking(t, 10*time.Millisecond)
	defer close(server.release)
	server.stop()
	if err := <-server.stopped; err != nil {
		t.Errorf("Run() = %v", err)
	}
	if err := <-server.response; err == nil {
		t.Error("the open connection was not closed")
	}
}

func TestRunReportsServeErrors(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_ = listener.Close()
	if err := New(http.NotFoundHandler(), slog.New(slog.DiscardHandler)).Run(t.Context(), listener); err == nil {
		t.Error("Run() returned no error for a closed listener")
	}
}
