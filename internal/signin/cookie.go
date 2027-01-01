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
	cookieParts    = 5
)

// purpose tells what happens after a sign-in.
type purpose string

const (
	purposeAdmit  purpose = "admit"  // Admit the address of the member.
	purposeManage purpose = "manage" // Only show the admissions of the member.
)

func (p purpose) valid() bool {
	return p == purposeAdmit || p == purposeManage
}

// open is a sign-in between the start and the callback. The cookie needs no signature: a
// member can change only their own, and the callback validates everything again.
type open struct {
	attempt   provider.Attempt
	purpose   purpose
	returnURL string
}

func (o open) encode() string {
	parts := []string{o.attempt.State, o.attempt.Nonce, o.attempt.Verifier, string(o.purpose), o.returnURL}
	return base64.RawURLEncoding.EncodeToString([]byte(strings.Join(parts, " ")))
}

func decode(value string) (open, bool) {
	text, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return open{}, false
	}
	parts := strings.SplitN(string(text), " ", cookieParts)
	if len(parts) != cookieParts || parts[0] == "" || parts[1] == "" || parts[2] == "" || !purpose(parts[3]).valid() {
		return open{}, false
	}
	return open{
		attempt:   provider.Attempt{State: parts[0], Nonce: parts[1], Verifier: parts[2]},
		purpose:   purpose(parts[3]),
		returnURL: parts[4],
	}, true
}

func setCookie(w http.ResponseWriter, name, value string, lifetime time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: value, Path: "/", MaxAge: int(lifetime.Seconds()),
		Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode,
	})
}

func deleteCookie(w http.ResponseWriter) {
	setCookie(w, cookieName, "", -time.Second)
}
