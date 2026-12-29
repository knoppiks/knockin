package config

import (
	"log/slog"
	"net/netip"
	"strings"
	"testing"
)

func environment(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

func TestLoad(t *testing.T) {
	config, err := Load(environment(map[string]string{
		"KNOCKIN_TRUSTED_PROXIES": "198.51.100.1",
		"KNOCKIN_STATIC":          "192.0.2.0/24",
		"KNOCKIN_LISTEN":          "127.0.0.1:8080",
		"KNOCKIN_LOG_LEVEL":       "debug",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if config.Listen != "127.0.0.1:8080" {
		t.Errorf("Listen = %q", config.Listen)
	}
	if config.LogLevel != slog.LevelDebug {
		t.Errorf("LogLevel = %v", config.LogLevel)
	}
	if !config.TrustedProxies.Contains(netip.MustParseAddr("198.51.100.1")) {
		t.Errorf("TrustedProxies = %v", config.TrustedProxies)
	}
	if !config.Static.Contains(netip.MustParseAddr("192.0.2.7")) {
		t.Errorf("Static = %v", config.Static)
	}
}

func TestLoadDefaults(t *testing.T) {
	config, err := Load(environment(map[string]string{"KNOCKIN_TRUSTED_PROXIES": "198.51.100.1"}))
	if err != nil {
		t.Fatal(err)
	}
	if config.Listen != ":3000" || len(config.Static) != 0 || config.LogLevel != slog.LevelInfo {
		t.Errorf("Load() = %+v, want :3000, no static ranges and INFO", config)
	}
}

func TestLoadNamesInvalidLogLevel(t *testing.T) {
	_, err := Load(environment(map[string]string{
		"KNOCKIN_TRUSTED_PROXIES": "198.51.100.1",
		"KNOCKIN_LOG_LEVEL":       "loud",
	}))
	if err == nil || !strings.Contains(err.Error(), "KNOCKIN_LOG_LEVEL") {
		t.Errorf("Load() error = %v, want one that names KNOCKIN_LOG_LEVEL", err)
	}
}

func TestLoadNamesInvalidSettings(t *testing.T) {
	tests := []struct {
		name            string
		trusted, static string
		want            []string
	}{
		{"missing proxies", "", "", []string{"KNOCKIN_TRUSTED_PROXIES is required"}},
		{"blank proxies", " , ", "", []string{"KNOCKIN_TRUSTED_PROXIES is required"}},
		{"invalid proxies", "traefik", "", []string{"KNOCKIN_TRUSTED_PROXIES", `"traefik"`}},
		{"invalid static range", "198.51.100.1", "192.0.2.0/33", []string{"KNOCKIN_STATIC", `"192.0.2.0/33"`}},
		{"static address without a prefix length", "198.51.100.1", "192.0.2.1", []string{"KNOCKIN_STATIC"}},
		{"both invalid", "x", "y", []string{"KNOCKIN_TRUSTED_PROXIES", "KNOCKIN_STATIC"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := Load(environment(map[string]string{
				"KNOCKIN_TRUSTED_PROXIES": test.trusted,
				"KNOCKIN_STATIC":          test.static,
			}))
			if err == nil {
				t.Fatal("Load() returned no error")
			}
			for _, want := range test.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not contain %q", err, want)
				}
			}
		})
	}
}
