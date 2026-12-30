package signin

import (
	"net/netip"

	"github.com/knoppiks/knockin/internal/ranges"
)

const ipv6PrefixLength = 64

var (
	globalIPv6 = netip.MustParsePrefix("2000::/3")

	// A client with one of these addresses usually means that the proxy hides the real one, or
	// that unrelated clients share the range.
	refused = ranges.Ranges{
		netip.MustParsePrefix("0.0.0.0/8"),
		netip.MustParsePrefix("10.0.0.0/8"),
		netip.MustParsePrefix("100.64.0.0/10"), // Carrier-grade NAT.
		netip.MustParsePrefix("127.0.0.0/8"),
		netip.MustParsePrefix("169.254.0.0/16"),
		netip.MustParsePrefix("172.16.0.0/12"),
		netip.MustParsePrefix("192.0.0.0/24"),
		netip.MustParsePrefix("192.168.0.0/16"),
		netip.MustParsePrefix("198.18.0.0/15"),
		netip.MustParsePrefix("224.0.0.0/3"),
		netip.MustParsePrefix("2001::/32"), // Teredo.
	}
)

// isPublic tells whether address can belong to one household.
func isPublic(address netip.Addr) bool {
	if address.Is6() && !globalIPv6.Contains(address) {
		return false
	}
	return address.IsValid() && !refused.Contains(address)
}

// household returns the range that a sign-in from address admits.
func household(address netip.Addr) netip.Prefix {
	bits := address.BitLen()
	if address.Is6() {
		bits = ipv6PrefixLength
	}
	return netip.PrefixFrom(address, bits).Masked()
}
