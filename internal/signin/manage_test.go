package signin

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/knoppiks/knockin/internal/provider"
)

func (b *browser) changePurpose(to purpose) {
	b.t.Helper()
	started, ok := decode(b.cookie.Value)
	if !ok {
		b.t.Fatal("cannot decode the cookie")
	}
	started.purpose = to
	b.cookie.Value = started.encode()
}

// manage signs in only to see the admissions.
func (b *browser) manage() *httptest.ResponseRecorder {
	b.t.Helper()
	response := b.post("/sign-in", url.Values{"purpose": {"manage"}}, "same-origin")
	expectStatus(b.t, response, http.StatusSeeOther)
	return b.get("/callback?" + b.server.SignIn(b.t, response.Header().Get("Location")).Encode())
}

func (b *browser) revoke(prefix string) *httptest.ResponseRecorder {
	b.t.Helper()
	return b.post("/revoke", url.Values{"range": {prefix}}, "same-origin")
}

func expectBody(t *testing.T, response *httptest.ResponseRecorder, want, notWant []string) {
	t.Helper()
	body := response.Body.String()
	for _, text := range want {
		if !strings.Contains(body, text) {
			t.Errorf("the page does not contain %q:\n%s", text, body)
		}
	}
	for _, text := range notWant {
		if strings.Contains(body, text) {
			t.Errorf("the page contains %q:\n%s", text, body)
		}
	}
}

var (
	ofAda = admitted{netip.MustParsePrefix("203.0.113.7/32"), "ada", "Ada"}
	ofBob = admitted{netip.MustParsePrefix("203.0.113.99/32"), "bob", "Bob"}
)

func TestManageAdmitsNothing(t *testing.T) {
	tests := map[string]func(*browser){
		"public address":   func(*browser) {},
		"private address":  func(b *browser) { b.address = "10.0.0.7" },
		"static address":   func(b *browser) { b.address = "192.0.2.5" },
		"unknown address":  func(b *browser) { b.address = "unknown" },
		"not in the group": func(b *browser) { b.server.IDToken = map[string]any{"groups": []string{"guests"}} },
		"no groups":        func(b *browser) { b.server.IDToken = map[string]any{"groups": nil} },
	}
	for name, setup := range tests {
		t.Run(name, func(t *testing.T) {
			b := newBrowser(t)
			setup(b)
			expectRedirect(t, b.manage(), "/admissions")
			expectBody(t, b.get("/admissions"), []string{"Signed in as Ada", "no address"}, nil)
			b.expectNoAdmission()
			if len(b.messages) != 0 {
				t.Errorf("notifications = %q, want none", b.messages)
			}
		})
	}
}

func TestAdmissionsNeedASession(t *testing.T) {
	b := newBrowser(t)
	b.admissions.admitted = []admitted{ofAda}
	expectBody(t, b.get("/admissions"), []string{`name="purpose" value="manage"`, "Sign in"}, []string{"203.0.113.7", "/revoke"})
	expectRedirect(t, b.revoke("203.0.113.7/32"), "/admissions")
	if len(b.admissions.admitted) != 1 {
		t.Error("a request without a session revoked an admission")
	}
}

func TestMembersSeeAndRevokeOnlyTheirOwnAdmissions(t *testing.T) {
	b := newBrowser(t)
	b.admissions.admitted = []admitted{ofAda, ofBob}
	b.manage()
	expectBody(t, b.get("/admissions"),
		[]string{"203.0.113.7/32", "Your current address", "about 3 days ago", "about 11 days"}, []string{"203.0.113.99", "Bob"})

	expectStatus(t, b.revoke("203.0.113.99/32"), http.StatusNotFound)
	if !slices.Contains(b.admissions.admitted, ofBob) {
		t.Fatal("ada revoked the admission of bob")
	}
	response := b.revoke("203.0.113.7/32")
	expectStatus(t, response, http.StatusOK)
	expectBody(t, response, []string{"You revoked the access of 203.0.113.7/32", "no address"}, []string{"still has access"})
	if !slices.Equal(b.admissions.admitted, []admitted{ofBob}) {
		t.Errorf("admitted %+v, want only the one of bob", b.admissions.admitted)
	}
	if !strings.Contains(b.log.String(), "revoked an admission") {
		t.Error("the log does not have the revocation")
	}
	for _, prefix := range []string{"203.0.113.7/32", "", "nonsense"} {
		expectStatus(t, b.revoke(prefix), http.StatusNotFound)
	}
}

func TestRevokeTellsThatTheRangeStillHasAccess(t *testing.T) {
	static := admitted{netip.MustParsePrefix("192.0.2.5/32"), "ada", "Ada"}
	shared := ofAda
	shared.owner, shared.name = "bob", "Bob"
	for name, list := range map[string][]admitted{"other member": {ofAda, shared}, "static range": {static}} {
		b := newBrowser(t)
		b.address = "198.51.100.77"
		b.admissions.admitted = slices.Clone(list)
		b.manage()
		response := b.revoke(list[0].prefix.String())
		if !strings.Contains(response.Body.String(), "still has access") || strings.Contains(response.Body.String(), "Bob") {
			t.Errorf("%s: the page does not explain the access correctly:\n%s", name, response.Body)
		}
	}
}

func TestRevokeReportsAStoreFailure(t *testing.T) {
	b := newBrowser(t)
	b.admissions.admitted = []admitted{ofAda}
	b.manage()
	b.admissions.err = errors.New("disk full")
	response := b.revoke("203.0.113.7/32")
	expectStatus(t, response, http.StatusInternalServerError)
	expectBody(t, response, []string{"can come back after a restart"}, nil)
}

func TestOnlyTheOwnPageRevokes(t *testing.T) {
	for _, site := range []string{"cross-site", "same-site"} {
		b := newBrowser(t)
		b.admissions.admitted = []admitted{ofAda}
		b.manage()
		expectStatus(t, b.post("/revoke", url.Values{"range": {"203.0.113.7/32"}}, site), http.StatusForbidden)
		if len(b.admissions.admitted) != 1 {
			t.Errorf("%s: the request revoked an admission", site)
		}
	}
}

func TestStartNeedsAPurpose(t *testing.T) {
	b := newBrowser(t)
	expectStatus(t, b.post("/sign-in", url.Values{}, "same-origin"), http.StatusBadRequest)
	if b.cookie != nil {
		t.Error("the request started a sign-in")
	}
}

func TestSignInToAdmitStartsASession(t *testing.T) {
	b := newBrowser(t)
	b.signIn(service)
	expectBody(t, b.get("/admissions"), []string{"203.0.113.7/32"}, nil)
	c := b.session
	if !strings.HasPrefix(c.Name, "__Host-") || !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode ||
		c.Path != "/" || c.Domain != "" || c.MaxAge != 3600 {
		t.Errorf("cookie = %+v", c)
	}
}

func TestSessionCookie(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	s := newSessions(func() time.Time { return now })
	valid := s.create(provider.Member{Subject: "ada", Name: "Ada"})
	other := newSessions(s.now).create(provider.Member{Subject: "ada"})
	body, signature, _ := strings.Cut(valid, ".")
	bobsBody, _, _ := strings.Cut(s.create(provider.Member{Subject: "bob"}), ".")
	read := func(value string) bool {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.AddCookie(&http.Cookie{Name: sessionCookieName, Value: value})
		member, ok := s.read(r)
		return ok && member.Subject == "ada" && member.Name == "Ada"
	}
	if !read(valid) {
		t.Error("the valid cookie was refused")
	}
	for name, value := range map[string]string{
		"empty": "", "no signature": body, "empty signature": body + ".", "other key": other,
		"other member": bobsBody + "." + signature, "no member": s.create(provider.Member{}),
		"signed nonsense": "!." + strings.SplitN(s.create(provider.Member{Subject: "ada"}), ".", 2)[1],
	} {
		if read(value) {
			t.Errorf("%s: the cookie was accepted", name)
		}
	}
	now = now.Add(time.Hour - time.Second)
	if !read(valid) {
		t.Error("the cookie ended too early")
	}
	now = now.Add(time.Second)
	if read(valid) {
		t.Error("the cookie is valid after one hour")
	}
	// Browsers refuse longer cookies.
	longest := s.create(provider.Member{Subject: strings.Repeat("s", 255), Name: shortenName(strings.Repeat("\U0001F3E0", 500))})
	if len(longest) > 4000 {
		t.Errorf("the longest cookie has %d bytes", len(longest))
	}
}

func TestNotifyOnlyForNewAdmissions(t *testing.T) {
	b := newBrowser(t)
	b.signIn(service)
	b.signIn(service)
	if want := []string{"Ada gave access to 203.0.113.7/32 for about 14 days."}; !slices.Equal(b.messages, want) {
		t.Errorf("notifications = %q, want %q", b.messages, want)
	}
}

func TestLogNamesTheGroups(t *testing.T) {
	b := newBrowser(t)
	b.server.IDToken = map[string]any{"groups": []string{"guests", "Household"}}
	expectStatus(t, b.signIn(service), http.StatusForbidden)
	if log := b.log.String(); !strings.Contains(log, `expected=household`) || !strings.Contains(log, `groups="guests, Household"`) {
		t.Errorf("the log does not name the groups: %s", log)
	}
}

func TestLogLimitsTheGroups(t *testing.T) {
	b := newBrowser(t)
	b.server.IDToken = map[string]any{"groups": []string{strings.Repeat("g", 5000)}}
	expectStatus(t, b.signIn(service), http.StatusForbidden)
	if got := strings.Count(b.log.String(), "gg"); got != longestGroupLog/2 {
		t.Errorf("the log has %d pairs of the group name, want %d", got, longestGroupLog/2)
	}
}
