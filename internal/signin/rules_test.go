package signin

import (
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestReturnURL(t *testing.T) {
	policy := returnPolicy{domain: "example.org", ownHost: "knockin.example.org"}
	for raw, want := range map[string]string{
		"https://example.org":                     "https://example.org",
		"https://tv.example.org/a?b=c#d":          "https://tv.example.org/a?b=c#d",
		"https://a.b.example.org:8443/":           "https://a.b.example.org:8443/",
		"HTTPS://TV.Example.ORG/":                 "https://TV.Example.ORG/",
		"https://tv.example.org/?u=https://x.net": "https://tv.example.org/?u=https://x.net",
	} {
		if got := policy.parse(raw); got != want {
			t.Errorf("parse(%q) = %q, want %q", raw, got, want)
		}
	}
	for _, raw := range []string{
		"",
		"/",
		"//example.net",
		"tv.example.org",
		"http://tv.example.org/",
		"javascript:alert(1)//example.org",
		"https:tv.example.org",
		"https:///tv.example.org",
		"https://example.net/",
		"https://example.net/.example.org",
		"https://example.net?.example.org",
		"https://example.net#.example.org",
		"https://evil-example.org/",
		"https://example.org.example.net/",
		"https://example.org@example.net/",
		"https://example.net@tv.example.org/",
		"https://user:password@tv.example.org/",
		`https://example.net\.example.org/`,
		`https://example.net\@tv.example.org/`,
		"https://example.net%2f.example.org/",
		"https://example.net\t.example.org/",
		"https://example.net\n.example.org/",
		"https://example.net;.example.org/",
		"https://éxample.net／.example.org/",
		"https://tv.example.org./",
		"https://[::1].example.org/",
		"https://tv.example.org:port/",
		"https://knockin.example.org/",
		"https://KNOCKIN.example.org:8443/?return=x",
		"https://tv.example.org/" + strings.Repeat("a", longestReturnURL),
		"https://tv.example.org/" + strings.Repeat("é", longestReturnURL/4),
	} {
		if got := policy.parse(raw); got != "" {
			t.Errorf("parse(%q) = %q, want no URL", raw, got)
		}
	}
}

func TestIsPublic(t *testing.T) {
	tests := map[bool][]string{
		true: {
			"203.0.113.7", "192.0.2.1", "9.255.255.255", "11.0.0.0", "100.63.255.255", "100.128.0.0", "172.15.0.1",
			"172.32.0.1", "192.0.1.1", "223.255.255.255", "2001:db8:a::1", "2001:1::1", "2a00::1", "3fff:ffff::1",
		},
		false: {
			"0.0.0.0", "10.0.0.1", "100.64.0.1", "100.127.255.255", "127.0.0.1", "169.254.1.1", "172.16.0.1",
			"172.31.255.255", "192.0.0.1", "192.168.1.1", "198.18.0.1", "198.19.255.255", "224.0.0.1", "240.0.0.1",
			"255.255.255.255", "::", "::1", "fe80::1", "fc00::1", "fd12::1", "ff02::1", "64:ff9b::cb00:7107",
			"2001:0:1::1", "::ffff:203.0.113.7", "4000::1",
		},
	}
	for want, addresses := range tests {
		for _, address := range addresses {
			if got := isPublic(netip.MustParseAddr(address)); got != want {
				t.Errorf("isPublic(%s) = %v, want %v", address, got, want)
			}
		}
	}
	if isPublic(netip.Addr{}) {
		t.Error("the zero address is public")
	}
}

func TestAbout(t *testing.T) {
	for d, want := range map[time.Duration]string{
		14*day - time.Second:          "about 14 days",
		47*time.Hour + 30*time.Minute: "about 2 days",
		46 * time.Hour:                "about 46 hours",
		2*time.Hour - time.Second:     "about 2 hours",
		90 * time.Minute:              "about 90 minutes",
		time.Minute:                   "about 1 minute",
		time.Second:                   "about 1 minute",
	} {
		if got := about(d); got != want {
			t.Errorf("about(%v) = %q, want %q", d, got, want)
		}
	}
}
