package signin

import (
	"net/url"
	"regexp"
	"strings"
)

const longestReturnURL = 2048

var hostName = regexp.MustCompile(`^[a-z0-9._-]+$`)

// returnPolicy decides where the browser can go after the sign-in.
type returnPolicy struct {
	domain  string // In lowercase.
	ownHost string // The host of knockin. A return to it could cause a loop.
}

// parse returns the URL as knockin writes it, or an empty text if it is not permitted.
func (p returnPolicy) parse(raw string) string {
	if len(raw) > longestReturnURL {
		return ""
	}
	target, err := url.Parse(raw)
	if err != nil || target.Scheme != "https" || target.User != nil {
		return ""
	}
	host := strings.ToLower(target.Hostname())
	inDomain := host == p.domain || strings.HasSuffix(host, "."+p.domain)
	if !inDomain || host == p.ownHost || !hostName.MatchString(host) {
		return ""
	}
	if written := target.String(); len(written) <= longestReturnURL {
		return written
	}
	return ""
}
