package ntfy

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func newNotifier(url, token string) (notifier *Notifier, log *bytes.Buffer) {
	log = &bytes.Buffer{}
	return New(Config{URL: url, Token: token}, slog.New(slog.NewTextHandler(log, nil))), log
}

func TestSend(t *testing.T) {
	for token, authorization := range map[string]string{"": "", "tk_1": "Bearer tk_1"} {
		var got *http.Request
		var body []byte
		server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			got = r
			body, _ = io.ReadAll(r.Body)
		}))
		notifier, log := newNotifier(server.URL+"/topic", token)
		notifier.Send("Zoë gave access")
		notifier.Close(t.Context())
		server.Close()
		if got == nil || got.Method != http.MethodPost || got.URL.Path != "/topic" || string(body) != "Zoë gave access" ||
			got.Header.Get("Authorization") != authorization || got.Header.Get("Title") != "New admission" {
			t.Errorf("request = %+v with body %q", got, body)
		}
		if log.Len() != 0 {
			t.Errorf("log = %s, want none", log)
		}
	}
}

func TestFailuresAreLoggedWithoutTheTopic(t *testing.T) {
	var followed atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { followed.Store(true) }))
	defer target.Close()
	refusing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) }))
	defer refusing.Close()
	redirecting := httptest.NewServer(http.RedirectHandler(target.URL, http.StatusTemporaryRedirect))
	defer redirecting.Close()
	for name, url := range map[string]string{"refused": refusing.URL, "redirect": redirecting.URL, "no server": "http://127.0.0.1:1"} {
		notifier, log := newNotifier(url+"/secret-topic", "tk_1")
		notifier.Send("message")
		notifier.Close(t.Context())
		if !strings.Contains(log.String(), "cannot send") || strings.Contains(log.String(), "secret-topic") || strings.Contains(log.String(), "tk_1") {
			t.Errorf("%s: log = %q", name, log)
		}
	}
	if followed.Load() {
		t.Error("the notifier followed a redirect")
	}
}

func TestSlowServerDelaysNobody(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer server.Close()
	defer close(release)
	notifier, log := newNotifier(server.URL+"/topic", "")
	start := time.Now()
	for range longestWait + 1 {
		notifier.Send("message")
	}
	if !strings.Contains(log.String(), "dropped") {
		t.Errorf("log = %q, want a dropped notification", log)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	notifier.Close(ctx)
	if waited := time.Since(start); waited > 2*time.Second {
		t.Errorf("Send and Close took %v", waited)
	}
}
