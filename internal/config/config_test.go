package config

import (
	"log/slog"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/knoppiks/knockin/internal/admission"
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

func TestLoadAdmissionSettings(t *testing.T) {
	const names = "KNOCKIN_DB KNOCKIN_TTL KNOCKIN_RENEW KNOCKIN_MAX_TTL"
	tests := []struct {
		name   string
		values [4]string // In the order of names.
		db     string
		want   admission.Policy
	}{
		{"defaults", [4]string{}, "/data/knockin.db", admission.Policy{TTL: 14 * day, Renew: true}},
		{"all set", [4]string{"/tmp/k.db", "1m", "false", "90d"}, "/tmp/k.db",
			admission.Policy{TTL: time.Minute, MaxTTL: 90 * day}},
		{"equal limits", [4]string{"", "36h", "true", "36h"}, "/data/knockin.db",
			admission.Policy{TTL: 36 * time.Hour, Renew: true, MaxTTL: 36 * time.Hour}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			values := map[string]string{"KNOCKIN_TRUSTED_PROXIES": "198.51.100.1"}
			for i, name := range strings.Fields(names) {
				values[name] = test.values[i]
			}
			config, err := Load(environment(values))
			if err != nil {
				t.Fatal(err)
			}
			if config.DB != test.db || config.Admissions != test.want {
				t.Errorf("Load() = %q, %+v, want %q, %+v", config.DB, config.Admissions, test.db, test.want)
			}
		})
	}
}

func TestLoadNamesInvalidAdmissionSettings(t *testing.T) {
	tests := []struct{ name, value string }{
		{"KNOCKIN_TTL", "soon"},
		{"KNOCKIN_TTL", "59s"},
		{"KNOCKIN_RENEW", "maybe"},
		{"KNOCKIN_MAX_TTL", "0d"},
		{"KNOCKIN_MAX_TTL", "13d"},
	}
	for _, test := range tests {
		_, err := Load(environment(map[string]string{"KNOCKIN_TRUSTED_PROXIES": "198.51.100.1", test.name: test.value}))
		if err == nil || !strings.Contains(err.Error(), test.name) {
			t.Errorf("%s=%s: error = %v, want one that names the setting", test.name, test.value, err)
		}
	}
}

func TestWarnings(t *testing.T) {
	tests := []struct {
		name            string
		trusted, static string
		want            []string // The start of each warning.
	}{
		{"none", "198.51.100.1", "192.0.2.0/24", nil},
		{"overlap", "192.0.2.1", "192.0.2.0/24", []string{"KNOCKIN_STATIC overlaps"}},
		{"all IPv4 addresses", "0.0.0.0/0", "", []string{"KNOCKIN_TRUSTED_PROXIES contains all"}},
		{"both", "2001:db8::1, ::/0", "2001:db8:a::/64",
			[]string{"KNOCKIN_TRUSTED_PROXIES contains all", "KNOCKIN_STATIC overlaps"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			config, err := Load(environment(map[string]string{
				"KNOCKIN_TRUSTED_PROXIES": test.trusted, "KNOCKIN_STATIC": test.static,
			}))
			if err != nil {
				t.Fatal(err)
			}
			if got := config.Warnings(); !slices.EqualFunc(got, test.want, strings.HasPrefix) {
				t.Errorf("Warnings() = %q, want %q", got, test.want)
			}
		})
	}
}
