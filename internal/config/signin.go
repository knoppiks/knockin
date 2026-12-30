package config

import (
	"cmp"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/knoppiks/knockin/internal/provider"
)

const (
	defaultScopes      = "openid profile groups"
	defaultGroupsClaim = "groups"
)

var domainName = regexp.MustCompile(`^[a-z0-9_-]+(\.[a-z0-9_-]+)+$`)

// SignIn holds the settings of the sign-in.
type SignIn struct {
	URL      *url.URL // The public URL of knockin, without a path.
	Domain   string   // The domain of the services, in lowercase.
	Group    string
	Provider provider.Config
}

// loadSignIn returns nil if no setting of the sign-in is set.
func loadSignIn(getenv func(string) string) (*SignIn, error) {
	required := []string{
		"KNOCKIN_URL", "KNOCKIN_DOMAIN", "KNOCKIN_OIDC_ISSUER", "KNOCKIN_OIDC_CLIENT_ID",
		"KNOCKIN_OIDC_CLIENT_SECRET", "KNOCKIN_OIDC_GROUP",
	}
	isSet := func(name string) bool { return getenv(name) != "" }
	if !slices.ContainsFunc(append([]string{"KNOCKIN_OIDC_SCOPES", "KNOCKIN_OIDC_GROUPS_CLAIM"}, required...), isSet) {
		return nil, nil
	}
	var missing []error
	for _, name := range required {
		if !isSet(name) {
			missing = append(missing, fmt.Errorf("%s is required for the sign-in", name))
		}
	}
	if len(missing) > 0 {
		return nil, errors.Join(missing...)
	}

	publicURL, urlErr := parseHTTPS("KNOCKIN_URL", getenv("KNOCKIN_URL"))
	if urlErr == nil && strings.Trim(publicURL.Path, "/") != "" {
		urlErr = errors.New("KNOCKIN_URL must not have a path")
	}
	_, issuerErr := parseHTTPS("KNOCKIN_OIDC_ISSUER", getenv("KNOCKIN_OIDC_ISSUER"))
	domain := strings.ToLower(getenv("KNOCKIN_DOMAIN"))
	var domainErr error
	if !domainName.MatchString(domain) {
		domainErr = fmt.Errorf("KNOCKIN_DOMAIN: %q is not a domain: write for example example.org", domain)
	}
	scopes := strings.Fields(cmp.Or(getenv("KNOCKIN_OIDC_SCOPES"), defaultScopes))
	var scopesErr error
	if !slices.Contains(scopes, "openid") {
		scopesErr = errors.New("KNOCKIN_OIDC_SCOPES must contain openid")
	}
	if err := errors.Join(urlErr, issuerErr, domainErr, scopesErr); err != nil {
		return nil, err
	}
	publicURL = &url.URL{Scheme: publicURL.Scheme, Host: publicURL.Host}
	return &SignIn{
		URL:    publicURL,
		Domain: domain,
		Group:  getenv("KNOCKIN_OIDC_GROUP"),
		Provider: provider.Config{
			Issuer:       getenv("KNOCKIN_OIDC_ISSUER"),
			ClientID:     getenv("KNOCKIN_OIDC_CLIENT_ID"),
			ClientSecret: getenv("KNOCKIN_OIDC_CLIENT_SECRET"),
			RedirectURL:  publicURL.JoinPath("callback").String(),
			Scopes:       scopes,
			GroupsClaim:  cmp.Or(getenv("KNOCKIN_OIDC_GROUPS_CLAIM"), defaultGroupsClaim),
		},
	}, nil
}

func parseHTTPS(name, value string) (*url.URL, error) {
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" ||
		parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, fmt.Errorf("%s: %q is not an https URL such as https://example.org", name, value)
	}
	return parsed, nil
}
