// Package client finds the address of the client that a reverse proxy reports.
package client

import (
	"net/http"
	"net/netip"
	"strings"
)

// Forwarded returns the last X-Forwarded-For entry. The proxy appends the address that
// it sees, so only this entry is trustworthy. The client can write all earlier ones.
func Forwarded(header http.Header) (netip.Addr, bool) {
	lines := header["X-Forwarded-For"]
	if len(lines) == 0 {
		return netip.Addr{}, false
	}
	last := lines[len(lines)-1]
	last = last[strings.LastIndexByte(last, ',')+1:]
	return parseAddress(strings.Trim(last, " \t"))
}

func parseAddress(value string) (netip.Addr, bool) {
	if inner, ok := strings.CutPrefix(value, "["); ok {
		if value, ok = strings.CutSuffix(inner, "]"); !ok {
			return netip.Addr{}, false
		}
	}
	address, err := netip.ParseAddr(value)
	if err != nil {
		return netip.Addr{}, false
	}
	return normalize(address), true
}

// Peer returns the address in http.Request.RemoteAddr.
func Peer(remoteAddr string) (netip.Addr, bool) {
	peer, err := netip.ParseAddrPort(remoteAddr)
	if err != nil {
		return netip.Addr{}, false
	}
	return normalize(peer.Addr()), true
}

// normalize makes an address comparable with the configured ranges: they are never
// IPv4-mapped, and they have no zone because it names an interface of one host only.
func normalize(address netip.Addr) netip.Addr {
	return address.Unmap().WithZone("")
}
