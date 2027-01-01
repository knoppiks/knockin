package signin

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/knoppiks/knockin/internal/provider"
)

const (
	sessionCookieName = "__Host-knockin-session"
	sessionLifetime   = time.Hour
	sessionKeyLength  = 32
)

// session lets a member see and revoke their own admissions. It gives no access to a service.
type session struct {
	Subject string `json:"sub"`
	Name    string `json:"name"`
	Expires int64  `json:"exp"` // Unix time in seconds.
}

// sessions signs the cookies. The key exists only in memory, so a restart ends all sessions.
type sessions struct {
	key []byte
	now func() time.Time
}

func newSessions(now func() time.Time) sessions {
	key := make([]byte, sessionKeyLength)
	_, _ = rand.Read(key) // It never returns an error.
	return sessions{key: key, now: now}
}

func (s sessions) create(member provider.Member) string {
	// A struct of texts and a number always has a JSON form.
	payload, _ := json.Marshal(session{
		Subject: member.Subject, Name: member.Name, Expires: s.now().Add(sessionLifetime).Unix(),
	})
	body := base64.RawURLEncoding.EncodeToString(payload)
	return body + "." + base64.RawURLEncoding.EncodeToString(s.sign(body))
}

func (s sessions) read(r *http.Request) (session, bool) {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		return session{}, false
	}
	body, signature, _ := strings.Cut(cookie.Value, ".")
	given, err := base64.RawURLEncoding.DecodeString(signature)
	if err != nil || !hmac.Equal(given, s.sign(body)) {
		return session{}, false
	}
	payload, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil {
		return session{}, false
	}
	var member session
	if err := json.Unmarshal(payload, &member); err != nil {
		return session{}, false
	}
	return member, member.Subject != "" && s.now().Unix() < member.Expires
}

func (s sessions) sign(body string) []byte {
	mac := hmac.New(sha256.New, s.key)
	mac.Write([]byte(body))
	return mac.Sum(nil)
}
