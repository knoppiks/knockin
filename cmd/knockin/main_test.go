package main

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/knoppiks/knockin/internal/admission"
	"github.com/knoppiks/knockin/internal/sqlite"
)

const (
	runMain = "KNOCKIN_TEST_RUN_MAIN"
	// Docker kills a container after this time.
	stopLimit = 10 * time.Second
)

// TestMain lets the test binary act as knockin, so that the tests can run a real process.
func TestMain(m *testing.M) {
	if os.Getenv(runMain) != "" {
		main()
		return
	}
	os.Exit(m.Run())
}

func command(t *testing.T, environment ...string) *exec.Cmd {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), os.Args[0])
	cmd.Env = append([]string{runMain + "=1"}, environment...)
	return cmd
}

var listenAttribute = regexp.MustCompile(`listen=(\S+)`)

func start(t *testing.T, db string, environment ...string) (cmd *exec.Cmd, url string) {
	t.Helper()
	cmd = command(t, append(environment, "KNOCKIN_TRUSTED_PROXIES=127.0.0.1", "KNOCKIN_STATIC=192.0.2.0/24", "KNOCKIN_LISTEN=127.0.0.1:0",
		"KNOCKIN_DB="+db)...)
	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	log := bufio.NewReader(stderr)
	line, err := log.ReadString('\n')
	if err != nil {
		t.Fatalf("no startup message: %v", err)
	}
	if !strings.Contains(line, "version=dev") {
		t.Errorf("the startup message has no version: %s", line)
	}
	go func() { _, _ = io.Copy(io.Discard, log) }()
	return cmd, "http://" + listenAttribute.FindStringSubmatch(line)[1]
}

func get(t *testing.T, url, forwardedFor string) int {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("X-Forwarded-For", forwardedFor)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	return response.StatusCode
}

func TestProcessAnswersAndExitsOnSignal(t *testing.T) {
	for _, signal := range []syscall.Signal{syscall.SIGTERM, syscall.SIGINT} {
		t.Run(signal.String(), func(t *testing.T) {
			cmd, url := start(t, filepath.Join(t.TempDir(), "knockin.db"))
			if got := get(t, url+"/healthz", ""); got != http.StatusOK {
				t.Errorf("/healthz = %d, want 200", got)
			}
			if got := get(t, url+"/check", "192.0.2.5"); got != http.StatusOK {
				t.Errorf("/check in a range = %d, want 200", got)
			}
			if got := get(t, url+"/check", "192.0.2.5, 203.0.113.7"); got != http.StatusForbidden {
				t.Errorf("/check outside the ranges = %d, want 403", got)
			}
			// The client still holds an idle connection here.
			stop(t, cmd, signal)
		})
	}
}

// The server waits about 5 seconds for a connection without a request. Browsers and HTTP clients
// open such connections in advance.
func TestProcessStopsWithASilentConnection(t *testing.T) {
	t.Parallel()
	cmd, url := start(t, filepath.Join(t.TempDir(), "knockin.db"))
	connection, err := net.Dial("tcp", strings.TrimPrefix(url, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = connection.Close() }()
	// The server accepts connections in order, so it has the silent one after this answer.
	if got := get(t, url+"/healthz", ""); got != http.StatusOK {
		t.Errorf("/healthz = %d, want 200", got)
	}
	stop(t, cmd, syscall.SIGTERM)
}

func stop(t *testing.T, cmd *exec.Cmd, signal os.Signal) {
	t.Helper()
	if err := cmd.Process.Signal(signal); err != nil {
		t.Fatal(err)
	}
	timeout := time.AfterFunc(stopLimit, func() { _ = cmd.Process.Kill() })
	defer timeout.Stop()
	if err := cmd.Wait(); err != nil {
		t.Errorf("knockin did not exit cleanly: %v", err)
	}
}

func TestProcessServesTheSignIn(t *testing.T) {
	// The provider does not exist. knockin must start and answer without it.
	cmd, url := start(t, filepath.Join(t.TempDir(), "knockin.db"), "KNOCKIN_URL=https://knockin.example.org",
		"KNOCKIN_DOMAIN=example.org", "KNOCKIN_OIDC_ISSUER=https://id.invalid", "KNOCKIN_OIDC_CLIENT_ID=knockin",
		"KNOCKIN_OIDC_CLIENT_SECRET=secret", "KNOCKIN_OIDC_GROUP=household")
	defer stop(t, cmd, syscall.SIGTERM)
	if got := get(t, url+"/", "203.0.113.7"); got != http.StatusNotFound {
		t.Errorf("/ on another host = %d, want 404", got)
	}
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url+"/check", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("X-Forwarded-For", "203.0.113.7")
	request.Header.Set("X-Forwarded-Method", "GET")
	request.Header.Set("Accept", "text/html")
	response, err := http.DefaultTransport.RoundTrip(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if got := response.Header.Get("Location"); response.StatusCode != http.StatusSeeOther || got != "https://knockin.example.org/" {
		t.Errorf("/check = %d %q, want a redirect to the sign-in", response.StatusCode, got)
	}
}

func openStore(t *testing.T, path string) *sqlite.Store {
	t.Helper()
	store, err := sqlite.Open(t.Context(), path, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func TestProcessKeepsAndRenewsAdmissions(t *testing.T) {
	db := filepath.Join(t.TempDir(), "knockin.db")
	created := time.Now().Add(-24 * time.Hour)
	expires := created.Add(48 * time.Hour)
	store := openStore(t, db)
	if err := store.Save(t.Context(), admission.Admission{
		Prefix: netip.MustParsePrefix("203.0.113.7/32"), Owner: "ada", Name: "Ada", Created: created, Expires: expires,
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	cmd, url := start(t, db)
	if got := get(t, url+"/check", "203.0.113.7"); got != http.StatusOK {
		t.Errorf("/check of an admitted address = %d, want 200", got)
	}
	stop(t, cmd, syscall.SIGTERM)

	store = openStore(t, db)
	defer func() { _ = store.Close() }()
	loaded, err := store.Load(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded) != 1 || !loaded[0].Expires.After(expires) {
		t.Errorf("the file has %+v, want one renewed admission", loaded)
	}
}

func TestProcessRefusesInvalidSettings(t *testing.T) {
	tests := map[string][]string{
		"KNOCKIN_TRUSTED_PROXIES": nil,
		"KNOCKIN_STATIC":          {"KNOCKIN_TRUSTED_PROXIES=127.0.0.1", "KNOCKIN_STATIC=nonsense"},
		"KNOCKIN_LISTEN": {"KNOCKIN_TRUSTED_PROXIES=127.0.0.1", "KNOCKIN_LISTEN=nonsense",
			"KNOCKIN_DB=" + filepath.Join(t.TempDir(), "knockin.db")},
		"KNOCKIN_DB":        {"KNOCKIN_TRUSTED_PROXIES=127.0.0.1", "KNOCKIN_DB=" + filepath.Join(t.TempDir(), "missing", "knockin.db")},
		"KNOCKIN_TTL":       {"KNOCKIN_TRUSTED_PROXIES=127.0.0.1", "KNOCKIN_TTL=nonsense"},
		"KNOCKIN_LOG_LEVEL": {"KNOCKIN_TRUSTED_PROXIES=127.0.0.1", "KNOCKIN_LOG_LEVEL=nonsense"},
	}
	for name, environment := range tests {
		t.Run(name, func(t *testing.T) {
			output, err := command(t, environment...).CombinedOutput()
			if err == nil {
				t.Error("knockin started")
			}
			if !strings.Contains(string(output), name) {
				t.Errorf("the message does not name %s: %s", name, output)
			}
		})
	}
}
