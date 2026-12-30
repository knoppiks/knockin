package check

import (
	"net/http"
	"net/url"
	"strings"
)

// isPageLoad tells whether a person sees the answer in a browser. Only a person can sign in.
func isPageLoad(header http.Header) bool {
	if header.Get("X-Forwarded-Method") != http.MethodGet {
		return false
	}
	mode, destination := header.Get("Sec-Fetch-Mode"), header.Get("Sec-Fetch-Dest")
	if mode == "" && destination == "" {
		return strings.Contains(header.Get("Accept"), "text/html")
	}
	return mode == "navigate" && destination == "document"
}

// signInLocation adds the URL of the refused request. The sign-in validates it.
func signInLocation(signInURL string, header http.Header) string {
	scheme, host := header.Get("X-Forwarded-Proto"), header.Get("X-Forwarded-Host")
	if scheme == "" || host == "" {
		return signInURL + "/"
	}
	original := scheme + "://" + host + header.Get("X-Forwarded-Uri")
	return signInURL + "/?return=" + url.QueryEscape(original)
}
