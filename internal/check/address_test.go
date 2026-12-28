package check

import (
	"net/http"
	"testing"
)

func TestClientAddress(t *testing.T) {
	tests := []struct {
		name  string
		lines []string
		want  string
	}{
		{"single entry", []string{"2001:DB8::1"}, "2001:db8::1"},
		{"last entry, not the one from the client", []string{"198.51.100.7, 203.0.113.7"}, "203.0.113.7"},
		{"last header line", []string{"198.51.100.7", "198.51.100.8, 203.0.113.7"}, "203.0.113.7"},
		{"surrounding space", []string{"198.51.100.7,\t203.0.113.7 "}, "203.0.113.7"},
		{"IPv4-mapped IPv6", []string{"::ffff:203.0.113.7"}, "203.0.113.7"},
		{"brackets", []string{"[2001:db8::1]"}, "2001:db8::1"},
		{"zone", []string{"fe80::1%eth0"}, "fe80::1"},
		{"no header", nil, ""},
		{"empty header", []string{""}, ""},
		{"empty last entry", []string{"203.0.113.7, "}, ""},
		{"empty last line", []string{"203.0.113.7", ""}, ""},
		{"malformed last entry", []string{"203.0.113.7, unknown"}, ""},
		{"port", []string{"203.0.113.7:443"}, ""},
		{"bracketed address with port", []string{"[2001:db8::1]:443"}, ""},
		{"open bracket", []string{"[2001:db8::1"}, ""},
		{"host name", []string{"example.org"}, ""},
		{"leading zeros", []string{"203.0.113.007"}, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			header := http.Header{}
			for _, line := range test.lines {
				header.Add("X-Forwarded-For", line)
			}
			got, ok := clientAddress(header)
			if ok != (test.want != "") || ok && got.String() != test.want {
				t.Errorf("clientAddress() = %v, %v, want %q", got, ok, test.want)
			}
		})
	}
}
