package ranges

import (
	"net/netip"
	"testing"
)

func TestContains(t *testing.T) {
	ranges, err := Parse("192.0.2.0/24, 2001:db8:1:2::/64,198.51.100.9/25")
	if err != nil {
		t.Fatal(err)
	}
	tests := map[string]bool{
		"192.0.2.42":           true,
		"192.0.3.1":            false,
		"198.51.100.1":         true,
		"198.51.100.128":       false,
		"2001:db8:1:2:abcd::1": true,
		"2001:db8:1:3::1":      false,
	}
	for address, want := range tests {
		if got := ranges.Contains(netip.MustParseAddr(address)); got != want {
			t.Errorf("Contains(%s) = %v, want %v", address, got, want)
		}
	}
}

func TestParseIgnoresBlankEntries(t *testing.T) {
	for _, list := range []string{"", " , "} {
		ranges, err := Parse(list)
		if err != nil || len(ranges) != 0 {
			t.Errorf("Parse(%q) = %v, %v, want no ranges", list, ranges, err)
		}
	}
}

func TestParseRejects(t *testing.T) {
	for _, list := range []string{
		"203.0.113.7",
		"203.0.113.0/33",
		"203.0.113.0/x",
		"203.0.113.0/",
		"example.org/24",
		"192.0.2.4/8/1",
		"192.0.2.0/24,nonsense",
		"::ffff:192.0.2.0/120",
		"fe80::%eth0/64",
	} {
		if ranges, err := Parse(list); err == nil {
			t.Errorf("Parse(%q) = %v, want an error", list, ranges)
		}
	}
}

func TestParseWithAddresses(t *testing.T) {
	ranges, err := ParseWithAddresses("192.0.2.1, 2001:db8::1, 198.51.100.0/24")
	if err != nil {
		t.Fatal(err)
	}
	tests := map[string]bool{
		"192.0.2.1":    true,
		"192.0.2.2":    false,
		"2001:db8::1":  true,
		"2001:db8::2":  false,
		"198.51.100.7": true,
	}
	for address, want := range tests {
		if got := ranges.Contains(netip.MustParseAddr(address)); got != want {
			t.Errorf("Contains(%s) = %v, want %v", address, got, want)
		}
	}
}

func TestParseWithAddressesRejects(t *testing.T) {
	for _, list := range []string{"proxy.example.org", "192.0.2.1:80", "::ffff:192.0.2.1", "fe80::1%eth0", "192.0.2.0/33"} {
		if ranges, err := ParseWithAddresses(list); err == nil {
			t.Errorf("ParseWithAddresses(%q) = %v, want an error", list, ranges)
		}
	}
}
