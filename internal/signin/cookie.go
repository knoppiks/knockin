package signin

import (
	"encoding/base64"
	"net/http"
	"strings"
	"time"

	"github.com/knoppiks/knockin/internal/provider"
)

const (
	// Browsers accept the prefix only from this exact host, so a service on a sibling host
	// cannot set the cookie.
	cookieName     = "__Host-knockin-sign-in"
	cookieLifetime = 10 * time.Minute
	cookieParts    = 4
)

// open is a sign-in between the start and the callback. The cookie needs no signature: a
// member can change only their own, and the callback validates everything again.
type open struct {
	attempt   provider.Attempt
	returnURL string
}

func (o open) encode() string {
	parts := []string{o.attempt.State, o.attempt.Nonce, o.attempt.Verifier, o.returnURL}
	return base64.RawURLEncoding.EncodeToString([]byte(strings.Join(parts, " ")))
}

func decode(value string) (open, bool) {
	text, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return open{}, false
	}
	parts := strings.SplitN(string(text), " ", cookieParts)
	if len(parts) != cookieParts || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return open{}, false
	}
	return open{
		attempt:   provider.Attempt{State: parts[0], Nonce: parts[1], Verifier: parts[2]},
		returnURL: parts[3],
	}, true
}

func setCookie(w http.ResponseWriter, value string, lifetime time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: value, Path: "/", MaxAge: int(lifetime.Seconds()),
		Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode,
	})
}

func deleteCookie(w http.ResponseWriter) {
	setCookie(w, "", -time.Second)
}
