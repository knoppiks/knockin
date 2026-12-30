package check

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/knoppiks/knockin/internal/ranges"
)

func mustParse(t testing.TB, list string) ranges.Ranges {
	t.Helper()
	parsed, err := ranges.ParseWithAddresses(list)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

// admitted is a fake of Admissions.
type admitted map[netip.Addr]bool

func (a admitted) Use(address netip.Addr) bool { return a[address] }

func newRequest(peer string, forwardedFor ...string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/check", nil)
	r.RemoteAddr = peer
	for _, line := range forwardedFor {
		r.Header.Add("X-Forwarded-For", line)
	}
	return r
}

func TestHandler(t *testing.T) {
	handler := NewHandler(
		mustParse(t, "198.51.100.1, 2001:db8:ffff::/64, fe80::/64"),
		mustParse(t, "192.0.2.0/24, 2001:db8:a::/64"),
		admitted{netip.MustParseAddr("203.0.113.200"): true},
		"https://knockin.example.org",
		slog.New(slog.DiscardHandler),
	)
	const proxy = "198.51.100.1:4711"
	tests := []struct {
		name    string
		request *http.Request
		want    int
	}{
		{"address in a static range", newRequest(proxy, "192.0.2.5"), http.StatusOK},
		{"IPv6 address in a static range", newRequest(proxy, "2001:db8:a::5"), http.StatusOK},
		{"IPv4-mapped client", newRequest(proxy, "::ffff:192.0.2.5"), http.StatusOK},
		{"IPv4-mapped peer", newRequest("[::ffff:198.51.100.1]:4711", "192.0.2.5"), http.StatusOK},
		{"IPv6 peer", newRequest("[2001:db8:ffff::1]:4711", "192.0.2.5"), http.StatusOK},
		{"link-local peer with a zone", newRequest("[fe80::1%eth0]:4711", "192.0.2.5"), http.StatusOK},
		{"admitted address", newRequest(proxy, "203.0.113.200"), http.StatusOK},
		{"IPv4-mapped admitted address", newRequest(proxy, "::ffff:203.0.113.200"), http.StatusOK},
		{"untrusted peer with an admitted address", newRequest("203.0.113.200:4711", "203.0.113.200"), http.StatusForbidden},
		{"address in no range", newRequest(proxy, "203.0.113.7"), http.StatusForbidden},
		{"no header", newRequest(proxy), http.StatusForbidden},
		{"malformed header", newRequest(proxy, "unknown"), http.StatusForbidden},
		{"forged first entry", newRequest(proxy, "192.0.2.5, 203.0.113.7"), http.StatusForbidden},
		{"forged first line", newRequest(proxy, "192.0.2.5", "203.0.113.7"), http.StatusForbidden},
		{"untrusted peer", newRequest("203.0.113.7:4711", "192.0.2.5"), http.StatusForbidden},
		{"untrusted peer in a static range", newRequest("192.0.2.5:4711", "192.0.2.5"), http.StatusForbidden},
		{"peer without an address", newRequest("@", "192.0.2.5"), http.StatusForbidden},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, test.request)
			if response.Code != test.want {
				t.Errorf("status = %d, want %d", response.Code, test.want)
			}
		})
	}
}

func TestHandlerWithoutRangesRefuses(t *testing.T) {
	handler := NewHandler(nil, nil, admitted{}, "", slog.New(slog.DiscardHandler))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, newRequest("192.0.2.5:4711", "192.0.2.5"))
	if response.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", response.Code)
	}
}

func TestHandlerLogsUntrustedPeersOnce(t *testing.T) {
	var log bytes.Buffer
	handler := NewHandler(nil, nil, admitted{}, "", slog.New(slog.NewTextHandler(&log, nil)))
	for range 100 {
		handler.ServeHTTP(httptest.NewRecorder(), newRequest("203.0.113.7:4711", "192.0.2.5"))
	}
	if lines := strings.Count(log.String(), "\n"); lines != 1 {
		t.Errorf("got %d log lines, want 1:\n%s", lines, log.String())
	}
	if !strings.Contains(log.String(), "203.0.113.7") {
		t.Errorf("the log does not name the peer: %s", log.String())
	}
}

func TestHandlerLogsRefusalsAtDebugLevel(t *testing.T) {
	tests := []struct {
		name         string
		level        slog.Level
		forwardedFor string
		want         string // empty: no log line
	}{
		{"refused client", slog.LevelDebug, "203.0.113.7", "203.0.113.7"},
		{"malformed header", slog.LevelDebug, "unknown", "unknown"},
		{"admitted client", slog.LevelDebug, "192.0.2.5", ""},
		{"refused client at the default level", slog.LevelInfo, "203.0.113.7", ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var log bytes.Buffer
			handler := NewHandler(mustParse(t, "198.51.100.1"), mustParse(t, "192.0.2.0/24"), admitted{}, "",
				slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: test.level})))
			handler.ServeHTTP(httptest.NewRecorder(), newRequest("198.51.100.1:4711", test.forwardedFor))
			if test.want == "" && log.Len() != 0 || !strings.Contains(log.String(), test.want) {
				t.Errorf("log = %q, want %q", log.String(), test.want)
			}
		})
	}
}

func TestThrottle(t *testing.T) {
	now := time.Unix(0, 0)
	throttle := newThrottle(time.Minute, func() time.Time { return now })
	steps := []struct {
		after      time.Duration
		suppressed int
		ok         bool
	}{
		{0, 0, true},
		{time.Second, 0, false},
		{time.Second, 0, false},
		{time.Minute, 2, true},
		{time.Minute, 0, true},
	}
	for i, step := range steps {
		now = now.Add(step.after)
		if suppressed, ok := throttle.allow(); suppressed != step.suppressed || ok != step.ok {
			t.Errorf("step %d: allow() = %d, %v, want %d, %v", i, suppressed, ok, step.suppressed, step.ok)
		}
	}
}

type discardResponse struct{}

func (discardResponse) Header() http.Header         { return nil }
func (discardResponse) Write(b []byte) (int, error) { return len(b), nil }
func (discardResponse) WriteHeader(int)             {}

func TestHandlerDoesNotAllocate(t *testing.T) {
	handler := NewHandler(
		mustParse(t, "198.51.100.1"),
		mustParse(t, "192.0.2.0/24, 2001:db8:a::/64"),
		admitted{netip.MustParseAddr("203.0.113.200"): true},
		"https://knockin.example.org",
		slog.New(slog.DiscardHandler),
	)
	for _, client := range []string{"192.0.2.5", "2001:db8:a::5", "203.0.113.200", "203.0.113.7"} {
		request := newRequest("198.51.100.1:4711", "198.51.100.7, "+client)
		if allocations := testing.AllocsPerRun(100, func() {
			handler.ServeHTTP(discardResponse{}, request)
		}); allocations != 0 {
			t.Errorf("%s: %v allocations, want 0", client, allocations)
		}
	}
}

func BenchmarkHandler(b *testing.B) {
	handler := NewHandler(
		mustParse(b, "198.51.100.1"),
		mustParse(b, "192.0.2.0/24, 2001:db8:a::/64"),
		admitted{netip.MustParseAddr("203.0.113.200"): true},
		"https://knockin.example.org",
		slog.New(slog.DiscardHandler),
	)
	request := newRequest("198.51.100.1:4711", "198.51.100.7, 2001:db8:a::5")
	b.ReportAllocs()
	for b.Loop() {
		handler.ServeHTTP(discardResponse{}, request)
	}
}
