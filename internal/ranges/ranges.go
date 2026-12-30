// Package ranges parses lists of IP address ranges and tells whether an address is in one.
package ranges

import (
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
)

// Ranges is a set of IP address ranges.
type Ranges []netip.Prefix

// Parse reads a comma-separated list of CIDR ranges. It ignores blank entries.
func Parse(list string) (Ranges, error) {
	return parseList(list, netip.ParsePrefix)
}

// ParseWithAddresses is Parse, but an entry can also be a single address.
func ParseWithAddresses(list string) (Ranges, error) {
	return parseList(list, parsePrefixOrAddress)
}

// Contains tells whether address is in one of the ranges. An IPv4-mapped IPv6 address
// is not in an IPv4 range: unwrap it first.
func (r Ranges) Contains(address netip.Addr) bool {
	for _, prefix := range r {
		if prefix.Contains(address) {
			return true
		}
	}
	return false
}

// Overlaps tells whether an address is in both r and other.
func (r Ranges) Overlaps(other Ranges) bool {
	for _, prefix := range r {
		if slices.ContainsFunc(other, prefix.Overlaps) {
			return true
		}
	}
	return false
}

// ContainsAll tells whether r contains all IPv4 or all IPv6 addresses.
func (r Ranges) ContainsAll() bool {
	return slices.ContainsFunc(r, func(prefix netip.Prefix) bool { return prefix.Bits() == 0 })
}

func parseList(list string, parse func(string) (netip.Prefix, error)) (Ranges, error) {
	var ranges Ranges
	for entry := range strings.SplitSeq(list, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		prefix, err := parse(entry)
		if err != nil {
			return nil, fmt.Errorf("invalid range %q: %w", entry, err)
		}
		if prefix.Addr().Is4In6() {
			return nil, fmt.Errorf("invalid range %q: write an IPv4-mapped range in its IPv4 form", entry)
		}
		ranges = append(ranges, prefix.Masked())
	}
	return ranges, nil
}

func parsePrefixOrAddress(entry string) (netip.Prefix, error) {
	if strings.Contains(entry, "/") {
		return netip.ParsePrefix(entry)
	}
	address, err := netip.ParseAddr(entry)
	if err != nil {
		return netip.Prefix{}, err
	}
	if address.Zone() != "" {
		return netip.Prefix{}, errors.New("a zone is not supported")
	}
	return netip.PrefixFrom(address, address.BitLen()), nil
}
