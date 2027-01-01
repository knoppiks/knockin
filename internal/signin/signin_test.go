package signin

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/knoppiks/knockin/internal/admission"
	"github.com/knoppiks/knockin/internal/provider"
	"github.com/knoppiks/knockin/internal/provider/providertest"
	"github.com/knoppiks/knockin/internal/ranges"
)

const (
	home    = "203.0.113.7"
	service = "https://tv.example.org/films?id=1&sort=a"
)

type admitted struct {
	prefix      netip.Prefix
	owner, name string
}

type fakeAdmissions struct {
	admitted []admitted
	err      error
}

func (f *fakeAdmissions) Admit(_ context.Context, prefix netip.Prefix, owner, name string) (admission.Admission, bool, error) {
	if f.err != nil {
		return admission.Admission{}, false, f.err
	}
	isNew := !slices.ContainsFunc(f.admitted, func(a admitted) bool { return a.prefix == prefix && a.owner == owner })
	if isNew {
		f.admitted = append(f.admitted, admitted{prefix, owner, name})
	}
	return admission.Admission{Prefix: prefix, Owner: owner, Created: time.Now(), Expires: time.Now().Add(14 * day)}, isNew, nil
}

func (f *fakeAdmissions) Revoke(_ context.Context, key admission.Key) (bool, error) {
	before := len(f.admitted)
	f.admitted = slices.DeleteFunc(f.admitted, func(a admitted) bool { return a.prefix == key.Prefix && a.owner == key.Owner })
	return len(f.admitted) < before, f.err
}

func (f *fakeAdmissions) OwnedBy(owner string) []admission.Admission {
	var owned []admission.Admission
	for _, a := range f.admitted {
		if a.owner == owner {
			owned = append(owned, admission.Admission{
				Prefix: a.prefix, Owner: owner, Created: time.Now().Add(-3 * day), Expires: time.Now().Add(11 * day),
			})
		}
	}
	return owned
}

func (f *fakeAdmissions) Until(address netip.Addr) (time.Time, bool) {
	for _, a := range f.admitted {
		if a.prefix.Contains(address) {
			return time.Now().Add(14 * day), true
		}
	}
	return time.Time{}, false
}

// browser sends requests through the trusted proxy and keeps the cookies.
type browser struct {
	t          *testing.T
	handler    *Handler
	server     *providertest.Server
	admissions *fakeAdmissions
	log        *bytes.Buffer
	address    string
	peer       string
	host       string
	cookie     *http.Cookie // Of the open sign-in.
	session    *http.Cookie
	messages   []string // The notifications.
}

func newBrowser(t *testing.T) *browser {
	t.Helper()
	parse := func(list string) ranges.Ranges {
		parsed, err := ranges.Parse(list)
		if err != nil {
			t.Fatal(err)
		}
		return parsed
	}
	b := &browser{
		t: t, server: providertest.Start(t), admissions: &fakeAdmissions{}, log: &bytes.Buffer{},
		address: home, peer: "198.51.100.1:4711", host: "knockin.example.org",
	}
	b.handler = NewHandler(Config{
		URL:            &url.URL{Scheme: "https", Host: "knockin.example.org"},
		Domain:         "example.org",
		Group:          "household",
		TrustedProxies: parse("198.51.100.0/30"),
		Static:         parse("192.0.2.0/24"),
	}, provider.New(b.server.Config()), b.admissions, func(message string) { b.messages = append(b.messages, message) }, slog.New(slog.NewTextHandler(b.log, nil)))
	return b
}

func (b *browser) send(r *http.Request) *httptest.ResponseRecorder {
	b.t.Helper()
	r.RemoteAddr = b.peer
	if b.host != "" {
		r.Host = b.host
	}
	r.Header.Set("X-Forwarded-For", "192.0.2.1, "+b.address)
	for _, cookie := range []*http.Cookie{b.cookie, b.session} {
		if cookie != nil {
			r.AddCookie(cookie)
		}
	}
	response := httptest.NewRecorder()
	b.handler.ServeHTTP(response, r)
	for _, cookie := range response.Result().Cookies() {
		kept := &b.cookie
		if cookie.Name == sessionCookieName {
			kept = &b.session
		}
		if *kept = cookie; cookie.MaxAge < 0 {
			*kept = nil
		}
	}
	return response
}

func (b *browser) get(target string) *httptest.ResponseRecorder {
	b.t.Helper()
	return b.send(httptest.NewRequest(http.MethodGet, target, nil))
}

func (b *browser) start(returnURL, site string) *httptest.ResponseRecorder {
	b.t.Helper()
	return b.post("/sign-in", url.Values{"return": {returnURL}, "purpose": {"admit"}}, site)
}

func (b *browser) post(path string, form url.Values, site string) *httptest.ResponseRecorder {
	b.t.Helper()
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Sec-Fetch-Site", site)
	return b.send(r)
}

// signIn returns the answer to the callback.
func (b *browser) signIn(returnURL string) *httptest.ResponseRecorder {
	b.t.Helper()
	response := b.start(returnURL, "same-origin")
	expectStatus(b.t, response, http.StatusSeeOther)
	return b.get("/callback?" + b.server.SignIn(b.t, response.Header().Get("Location")).Encode())
}

func expectStatus(t *testing.T, response *httptest.ResponseRecorder, want int) {
	t.Helper()
	if response.Code != want {
		t.Errorf("status = %d, want %d: %s", response.Code, want, response.Body)
	}
}

func expectRedirect(t *testing.T, response *httptest.ResponseRecorder, want string) {
	t.Helper()
	expectStatus(t, response, http.StatusSeeOther)
	if got := response.Header().Get("Location"); got != want {
		t.Errorf("Location = %q, want %q", got, want)
	}
}

func (b *browser) expectNoAdmission() {
	b.t.Helper()
	if len(b.admissions.admitted) != 0 {
		b.t.Errorf("admitted %+v, want nothing", b.admissions.admitted)
	}
}

func TestSignInAdmitsTheHousehold(t *testing.T) {
	tests := []struct{ address, prefix, returnURL, location string }{
		{home, "203.0.113.7/32", service, service},
		{"2001:db8:a:b:1::7", "2001:db8:a:b::/64", "", "/"},
		{home, "203.0.113.7/32", "https://example.net/", "/"},
	}
	for _, test := range tests {
		b := newBrowser(t)
		b.address = test.address
		expectRedirect(t, b.signIn(test.returnURL), test.location)
		want := admitted{netip.MustParsePrefix(test.prefix), "ada", "Ada"}
		if len(b.admissions.admitted) != 1 || b.admissions.admitted[0] != want {
			t.Errorf("admitted %+v, want %+v", b.admissions.admitted, want)
		}
		if b.cookie != nil {
			t.Error("the browser still has the cookie")
		}
	}
}

func TestAddressAtTheCallbackCounts(t *testing.T) {
	b := newBrowser(t)
	target := b.start("", "same-origin").Header().Get("Location")
	b.address = "203.0.113.8"
	b.get("/callback?" + b.server.SignIn(t, target).Encode())
	if len(b.admissions.admitted) != 1 || b.admissions.admitted[0].prefix.String() != "203.0.113.8/32" {
		t.Errorf("admitted %+v, want 203.0.113.8/32", b.admissions.admitted)
	}
}

func TestSignInFailures(t *testing.T) {
	tests := []struct {
		name   string
		setup  func(*browser)
		status int
	}{
		{"not in the group", func(b *browser) { b.server.IDToken = map[string]any{"groups": []string{"Household", "guests"}} }, 403},
		{"no groups", func(b *browser) { b.server.IDToken = map[string]any{"groups": nil} }, 403},
		{"token for another client", func(b *browser) { b.server.IDToken = map[string]any{"aud": "other"} }, 502},
		{"private address", func(b *browser) { b.address = "10.0.0.7" }, 403},
		{"address of the proxy", func(b *browser) { b.address = "198.51.100.2" }, 403},
		{"no address", func(b *browser) { b.address = "unknown" }, 403},
		{"untrusted peer", func(b *browser) { b.peer = "203.0.113.9:4711" }, 403},
		{"store failure", func(b *browser) { b.admissions.err = errors.New("disk full") }, 500},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			b := newBrowser(t)
			test.setup(b)
			response := b.signIn(service)
			expectStatus(t, response, test.status)
			expectOnlyRestart(t, response, `href="/?return=https%3A%2F%2Ftv.example.org%2Ffilms%3Fid%3D1%26sort%3Da"`)
			if b.log.Len() == 0 {
				t.Error("the log does not have the reason")
			}
			b.expectNoAdmission()
		})
	}
}

// expectOnlyRestart makes sure that an error page leads to the start page. A form here would let
// a member admit an address that they do not see.
func expectOnlyRestart(t *testing.T, response *httptest.ResponseRecorder, link string) {
	t.Helper()
	body := response.Body.String()
	if !strings.Contains(body, link) || !strings.Contains(body, "Start again") || strings.Contains(body, "<form") {
		t.Errorf("want a page with the link %s and without a form:\n%s", link, body)
	}
}

func TestForeignLinksLeadToTheStartPage(t *testing.T) {
	expectOnlyRestart(t, newBrowser(t).get("/callback"), `href="/"`)
	expectOnlyRestart(t, newBrowser(t).start(service, "cross-site"), `href="/"`)
}

func TestPagesAreNoPositiveForwardAuthAnswer(t *testing.T) {
	tests := []struct{ name, host, header string }{
		{"internal host", "knockin:3000", ""},
		{"public host, method", "knockin.example.org", "X-Forwarded-Method"},
		{"public host, URI", "knockin.example.org", "X-Forwarded-Uri"},
	}
	for _, test := range tests {
		for _, path := range []string{"/", "/admissions", "/revoke", "/style.css"} {
			b := newBrowser(t)
			b.host = test.host
			r := httptest.NewRequest(http.MethodGet, path, nil)
			if test.header != "" {
				r.Header.Set(test.header, "GET")
			}
			if response := b.send(r); response.Code < 400 {
				t.Errorf("%s: %s = %d, want a refusal", test.name, path, response.Code)
			}
		}
	}
}

// hangingProvider answers only when the time limit ends.
type hangingProvider struct{}

func (hangingProvider) SignInURL(ctx context.Context, _ provider.Attempt) (string, error) {
	<-ctx.Done()
	return "", ctx.Err()
}

func (hangingProvider) Complete(ctx context.Context, _ provider.Attempt, _ string) (provider.Member, error) {
	<-ctx.Done()
	return provider.Member{}, ctx.Err()
}

func TestProviderHangs(t *testing.T) {
	b := newBrowser(t)
	target := b.start(service, "same-origin").Header().Get("Location")
	b.handler.provider, b.handler.timeout = hangingProvider{}, 10*time.Millisecond
	expectStatus(t, b.get("/callback?"+b.server.SignIn(t, target).Encode()), http.StatusBadGateway)
	expectStatus(t, b.start(service, "same-origin"), http.StatusBadGateway)
	b.expectNoAdmission()
}

func TestStaticAddressNeedsNoAdmission(t *testing.T) {
	b := newBrowser(t)
	b.address = "192.0.2.5"
	expectRedirect(t, b.signIn(service), service)
	b.expectNoAdmission()
}

func TestCallbackRefusesForgedRequests(t *testing.T) {
	tests := []struct {
		name   string
		change func(*browser, url.Values)
		status int
	}{
		{"no cookie", func(b *browser, _ url.Values) { b.cookie = nil }, 400},
		{"malformed cookie", func(b *browser, _ url.Values) { b.cookie.Value = "x" }, 400},
		{"incomplete cookie", func(b *browser, _ url.Values) { b.cookie.Value = open{purpose: purposeAdmit}.encode() }, 400},
		{"no purpose", func(b *browser, _ url.Values) { b.changePurpose("") }, 400},
		{"unknown purpose", func(b *browser, _ url.Values) { b.changePurpose("other") }, 400},
		{"wrong state", func(_ *browser, q url.Values) { q.Set("state", "other") }, 400},
		{"no state", func(_ *browser, q url.Values) { q.Del("state") }, 400},
		{"no code", func(_ *browser, q url.Values) { q.Del("code") }, 403},
		{"unknown code", func(_ *browser, q url.Values) { q.Set("code", "other") }, 502},
		{"refused by the provider", func(_ *browser, q url.Values) { q.Set("error", "access_denied") }, 403},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			b := newBrowser(t)
			query := b.server.SignIn(t, b.start(service, "same-origin").Header().Get("Location"))
			test.change(b, query)
			expectStatus(t, b.get("/callback?"+query.Encode()), test.status)
			b.expectNoAdmission()
		})
	}
}

func TestCallbackValidatesTheReturnURLAgain(t *testing.T) {
	b := newBrowser(t)
	query := b.server.SignIn(t, b.start("", "same-origin").Header().Get("Location"))
	started, ok := decode(b.cookie.Value)
	if !ok {
		t.Fatal("cannot decode the cookie")
	}
	started.returnURL = "https://example.net/"
	b.cookie.Value = started.encode()
	expectRedirect(t, b.get("/callback?"+query.Encode()), "/")
}

func TestOnlyTheOwnPageStartsASignIn(t *testing.T) {
	for _, site := range []string{"cross-site", "same-site"} {
		b := newBrowser(t)
		expectStatus(t, b.start(service, site), http.StatusForbidden)
		if b.cookie != nil {
			t.Errorf("%s: the request started a sign-in", site)
		}
	}
	expectStatus(t, newBrowser(t).get("/sign-in"), http.StatusMethodNotAllowed)
}

func TestCookie(t *testing.T) {
	b := newBrowser(t)
	const start = "https://tv.example.org/?q="
	b.start(start+strings.Repeat("a", longestReturnURL-len(start)), "same-origin")
	c := b.cookie
	if c == nil || c.Name != "__Host-knockin-sign-in" || !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode ||
		c.Path != "/" || c.Domain != "" || c.MaxAge != 600 {
		t.Fatalf("cookie = %+v", c)
	}
	if started, ok := decode(c.Value); !ok || len(started.returnURL) != longestReturnURL {
		t.Errorf("the cookie lost the longest return URL")
	}
	// Browsers refuse longer cookies.
	if size := len(c.Name) + len(c.Value); size > 4096 {
		t.Errorf("the cookie has %d bytes, want at most 4096", size)
	}
}

func TestProviderIsDown(t *testing.T) {
	b := newBrowser(t)
	b.server.Down = true
	expectStatus(t, b.start(service, "same-origin"), http.StatusBadGateway)
	if b.cookie != nil {
		t.Error("the browser has a cookie")
	}
	expectStatus(t, b.get("/"), http.StatusOK)
}

func TestStartPage(t *testing.T) {
	const signIn, again = "Sign in and give access", "Sign in again"
	escaped := "https://tv.example.org/films?id=1&amp;sort=a"
	tests := []struct {
		name          string
		setup         func(*browser)
		returnURL     string
		want, notWant []string
	}{
		{"new address", func(*browser) {}, service, []string{home, signIn, `value="` + escaped + `"`}, []string{again, "Continue"}},
		{"foreign page", func(*browser) {}, "https://example.net/", []string{signIn}, []string{"example.net"}},
		{"markup", func(*browser) {}, `https://tv.example.org/"><script>`, []string{signIn}, []string{"<script"}},
		{"admitted", func(b *browser) {
			b.admissions.admitted = []admitted{{netip.MustParsePrefix(home + "/32"), "ada", "Ada"}}
		}, service, []string{"about 14 days", again, `href="` + escaped + `"`}, []string{"Ada"}},
		{"static", func(b *browser) { b.address = "192.0.2.5" }, service, []string{"always has access", "Continue"}, []string{"<form"}},
		{"link to the admissions", func(b *browser) { b.address = "10.0.0.7" }, "", []string{`href="/admissions"`}, nil},
		{"private", func(b *browser) { b.address = "10.0.0.7" }, "", []string{"10.0.0.7", "not a public address"}, []string{"<form"}},
		{"proxy", func(b *browser) { b.address = "198.51.100.1" }, "", []string{"address of the proxy"}, []string{"<form"}},
		{"untrusted peer", func(b *browser) { b.peer = "203.0.113.9:1" }, "", []string{"cannot see your address"}, []string{"<form", home}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			b := newBrowser(t)
			test.setup(b)
			response := b.get("/?return=" + url.QueryEscape(test.returnURL))
			expectStatus(t, response, http.StatusOK)
			body := response.Body.String()
			for _, want := range test.want {
				if !strings.Contains(body, want) {
					t.Errorf("the page does not contain %q:\n%s", want, body)
				}
			}
			for _, notWant := range test.notWant {
				if strings.Contains(body, notWant) {
					t.Errorf("the page contains %q:\n%s", notWant, body)
				}
			}
		})
	}
}

func TestHeaders(t *testing.T) {
	b := newBrowser(t)
	for _, path := range []string{"/", "/callback", "/admissions", "/style.css", "/missing"} {
		header := b.get(path).Header()
		if !strings.Contains(header.Get("Content-Security-Policy"), "frame-ancestors 'none'") ||
			header.Get("Referrer-Policy") != "same-origin" || header.Get("X-Content-Type-Options") != "nosniff" ||
			header.Get("Cache-Control") != "no-store" {
			t.Errorf("%s: headers = %v", path, header)
		}
	}
	if got := b.get("/style.css").Header().Get("Content-Type"); got != "text/css; charset=utf-8" {
		t.Errorf("type of the style sheet = %q", got)
	}
}

func TestLogHasNoSecrets(t *testing.T) {
	b := newBrowser(t)
	b.signIn(service)
	b.server.WrongKey = true
	b.signIn(service)
	for _, secret := range []string{providertest.ClientSecret, "eyJ", "code="} {
		if strings.Contains(b.log.String(), secret) {
			t.Errorf("the log contains %q: %s", secret, b.log)
		}
	}
}
