package main

import (
	"bufio"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"
)

const runMain = "KNOCKIN_TEST_RUN_MAIN"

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

func start(t *testing.T) (cmd *exec.Cmd, url string) {
	t.Helper()
	cmd = command(t, "KNOCKIN_TRUSTED_PROXIES=127.0.0.1", "KNOCKIN_STATIC=192.0.2.0/24", "KNOCKIN_LISTEN=127.0.0.1:0")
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
			cmd, url := start(t)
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
			if err := cmd.Process.Signal(signal); err != nil {
				t.Fatal(err)
			}
			timeout := time.AfterFunc(5*time.Second, func() { _ = cmd.Process.Kill() })
			defer timeout.Stop()
			if err := cmd.Wait(); err != nil {
				t.Errorf("knockin did not exit cleanly: %v", err)
			}
		})
	}
}

func TestProcessRefusesInvalidSettings(t *testing.T) {
	tests := map[string][]string{
		"KNOCKIN_TRUSTED_PROXIES": nil,
		"KNOCKIN_STATIC":          {"KNOCKIN_TRUSTED_PROXIES=127.0.0.1", "KNOCKIN_STATIC=nonsense"},
		"KNOCKIN_LISTEN":          {"KNOCKIN_TRUSTED_PROXIES=127.0.0.1", "KNOCKIN_LISTEN=nonsense"},
		"KNOCKIN_LOG_LEVEL":       {"KNOCKIN_TRUSTED_PROXIES=127.0.0.1", "KNOCKIN_LOG_LEVEL=nonsense"},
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
