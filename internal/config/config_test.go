package config

import (
	"log/slog"
	"maps"
	"net/netip"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/knoppiks/knockin/internal/admission"
	"github.com/knoppiks/knockin/internal/provider"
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

// signInSettings returns valid settings with the given changes. An empty value unsets one.
func signInSettings(changes map[string]string) func(string) string {
	values := map[string]string{
		"KNOCKIN_TRUSTED_PROXIES":    "198.51.100.1",
		"KNOCKIN_URL":                "https://knockin.example.org/",
		"KNOCKIN_DOMAIN":             "Example.org",
		"KNOCKIN_OIDC_ISSUER":        "https://id.example.org/realms/home",
		"KNOCKIN_OIDC_CLIENT_ID":     "knockin",
		"KNOCKIN_OIDC_CLIENT_SECRET": "secret",
		"KNOCKIN_OIDC_GROUP":         "household",
	}
	maps.Copy(values, changes)
	return environment(values)
}

func TestLoadSignIn(t *testing.T) {
	config, err := Load(signInSettings(nil))
	if err != nil {
		t.Fatal(err)
	}
	want := &SignIn{
		URL:    &url.URL{Scheme: "https", Host: "knockin.example.org"},
		Domain: "example.org",
		Group:  "household",
		Provider: provider.Config{
			Issuer: "https://id.example.org/realms/home", ClientID: "knockin", ClientSecret: "secret",
			RedirectURL: "https://knockin.example.org/callback",
			Scopes:      []string{"openid", "profile", "groups"}, GroupsClaim: "groups",
		},
	}
	if !reflect.DeepEqual(config.SignIn, want) {
		t.Errorf("SignIn = %+v, want %+v", config.SignIn, want)
	}
	config, err = Load(signInSettings(map[string]string{
		"KNOCKIN_OIDC_SCOPES": "openid  email", "KNOCKIN_OIDC_GROUPS_CLAIM": "roles",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if got := config.SignIn.Provider; !slices.Equal(got.Scopes, []string{"openid", "email"}) || got.GroupsClaim != "roles" {
		t.Errorf("Provider = %+v, want the scopes openid and email, and the claim roles", got)
	}
}

func TestLoadWithoutSignIn(t *testing.T) {
	config, err := Load(environment(map[string]string{"KNOCKIN_TRUSTED_PROXIES": "198.51.100.1"}))
	if err != nil || config.SignIn != nil {
		t.Errorf("SignIn = %+v, %v, want nil", config.SignIn, err)
	}
}

func TestLoadNamesInvalidSignInSettings(t *testing.T) {
	tests := []struct{ name, value string }{
		{"KNOCKIN_URL", ""},
		{"KNOCKIN_URL", "http://knockin.example.org"},
		{"KNOCKIN_URL", "https://knockin.example.org/path"},
		{"KNOCKIN_URL", "https://knockin.example.org/?a=b"},
		{"KNOCKIN_URL", "knockin.example.org"},
		{"KNOCKIN_DOMAIN", ""},
		{"KNOCKIN_DOMAIN", "https://example.org"},
		{"KNOCKIN_DOMAIN", ".example.org"},
		{"KNOCKIN_DOMAIN", "org"},
		{"KNOCKIN_DOMAIN", "*.example.org"},
		{"KNOCKIN_OIDC_ISSUER", ""},
		{"KNOCKIN_OIDC_ISSUER", "http://id.example.org"},
		{"KNOCKIN_OIDC_CLIENT_ID", ""},
		{"KNOCKIN_OIDC_CLIENT_SECRET", ""},
		{"KNOCKIN_OIDC_GROUP", ""},
		{"KNOCKIN_OIDC_SCOPES", "profile"},
	}
	for _, test := range tests {
		_, err := Load(signInSettings(map[string]string{test.name: test.value}))
		if err == nil || !strings.Contains(err.Error(), test.name) {
			t.Errorf("%s=%q: error = %v, want one that names the setting", test.name, test.value, err)
		}
	}
	if _, err := Load(environment(map[string]string{
		"KNOCKIN_TRUSTED_PROXIES": "198.51.100.1", "KNOCKIN_OIDC_GROUPS_CLAIM": "roles",
	})); err == nil || !strings.Contains(err.Error(), "KNOCKIN_OIDC_ISSUER") {
		t.Errorf("only an optional setting: error = %v, want one that names the required ones", err)
	}
}

func TestLoadNtfy(t *testing.T) {
	const topic = "https://ntfy.example.org/knockin"
	config, err := Load(signInSettings(nil))
	if err != nil || config.Ntfy != nil {
		t.Errorf("Ntfy = %+v, %v, want nil", config.Ntfy, err)
	}
	config, err = Load(signInSettings(map[string]string{"KNOCKIN_NTFY_URL": topic, "KNOCKIN_NTFY_TOKEN": "tk_1"}))
	if err != nil || config.Ntfy == nil || config.Ntfy.URL != topic || config.Ntfy.Token != "tk_1" {
		t.Errorf("Ntfy = %+v, %v", config.Ntfy, err)
	}
	for _, value := range []string{"", "my-topic", "ftp://push.example.org/a", "https://push.example.org/", "https://a:b@push.example.org/a", topic + "?a=b"} {
		_, err := Load(signInSettings(map[string]string{"KNOCKIN_NTFY_URL": value, "KNOCKIN_NTFY_TOKEN": "tk_1"}))
		if err == nil || !strings.Contains(err.Error(), "KNOCKIN_NTFY_") || value != "" && strings.Contains(err.Error(), value) {
			t.Errorf("KNOCKIN_NTFY_URL=%q: error = %v, want one that names the setting but not the value", value, err)
		}
	}
}
