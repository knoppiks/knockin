// Package signin lets a member admit the address of their household.
package signin

import (
	"context"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/knoppiks/knockin/internal/client"
	"github.com/knoppiks/knockin/internal/provider"
	"github.com/knoppiks/knockin/internal/ranges"
)

const (
	// Shorter than the time that the server has to stop.
	providerTimeout = 7 * time.Second
	writeTimeout    = 10 * time.Second
	longestForm     = 16 << 10
	longestLogText  = 200
)

// Admissions gives addresses access.
type Admissions interface {
	Admit(ctx context.Context, prefix netip.Prefix, owner, name string) error
	// Until returns the end of the access, but does not count as use.
	Until(address netip.Addr) (time.Time, bool)
}

// Provider confirms the identity of a member.
type Provider interface {
	SignInURL(ctx context.Context, attempt provider.Attempt) (string, error)
	Complete(ctx context.Context, attempt provider.Attempt, code string) (provider.Member, error)
}

// Config holds the settings of the sign-in.
type Config struct {
	URL            *url.URL // The public URL of knockin.
	Domain         string   // The domain of the services.
	Group          string   // The group whose members can admit an address.
	TrustedProxies ranges.Ranges
	Static         ranges.Ranges
}

// Handler serves the pages of the sign-in.
type Handler struct {
	config     Config
	returns    returnPolicy
	provider   Provider
	admissions Admissions
	logger     *slog.Logger
	text       catalog
	mux        *http.ServeMux
	timeout    time.Duration // For all calls to the provider for one request.
}

// NewHandler returns a Handler for GET /, POST /sign-in, GET /callback and the style sheet. They
// exist only on the host of config.URL.
func NewHandler(config Config, identity Provider, admissions Admissions, logger *slog.Logger) *Handler {
	host := strings.ToLower(config.URL.Hostname())
	h := &Handler{
		config:     config,
		returns:    returnPolicy{domain: strings.ToLower(config.Domain), ownHost: host},
		provider:   identity,
		admissions: admissions,
		logger:     logger,
		text:       english,
		mux:        http.NewServeMux(),
		timeout:    providerTimeout,
	}
	// Without this, a link from a stranger in the same hotel could admit the hotel, because
	// the provider often does not ask a member who has a session there.
	sameOrigin := http.NewCrossOriginProtection()
	sameOrigin.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.fail(w, r, http.StatusForbidden, h.text.otherSite, "")
	}))
	h.mux.HandleFunc("GET "+host+"/{$}", h.showStart)
	h.mux.Handle("POST "+host+"/sign-in", sameOrigin.Handler(http.HandlerFunc(h.startSignIn)))
	h.mux.HandleFunc("GET "+host+"/callback", h.completeSignIn)
	h.mux.HandleFunc("GET "+host+"/style.css", serveStyle)
	return h
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	setHeaders(w.Header())
	if isForwardAuth(r.Header) {
		h.logger.WarnContext(r.Context(), "refused a request from the proxy: its forward-auth address must end with /check")
		w.WriteHeader(http.StatusForbidden)
		return
	}
	h.mux.ServeHTTP(w, r)
}

// isForwardAuth tells whether a proxy asks about a request to a service. If the operator forgets
// the path /check, the status 200 of a page would let everyone pass.
func isForwardAuth(header http.Header) bool {
	return header.Get("X-Forwarded-Method") != "" || header.Get("X-Forwarded-Uri") != ""
}

func (h *Handler) showStart(w http.ResponseWriter, r *http.Request) {
	returnURL := h.returns.parse(r.URL.Query().Get("return"))
	address, problem := h.address(r)
	content := page{Return: returnURL}
	if address.IsValid() {
		content.Address = address.String()
	}
	until, admitted := h.admissions.Until(address)
	switch {
	case h.config.Static.Contains(address):
		content.Paragraphs, content.Continue = []string{h.text.alwaysAccess}, returnURL
	case problem != "":
		content.Paragraphs = []string{problem}
	case admitted:
		content.Paragraphs, content.Continue = []string{h.text.accessFor(time.Until(until))}, returnURL
		content.SignInLabel = h.text.signInAgain
	default:
		content.Paragraphs = []string{h.text.everyDevice, h.text.checkNetwork}
		content.SignInLabel = h.text.signIn
	}
	h.render(w, r, http.StatusOK, content)
}

func (h *Handler) startSignIn(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, longestForm)
	returnURL := h.returns.parse(r.PostFormValue("return"))
	h.extendWriteTimeout(w, r)
	ctx, cancel := context.WithTimeout(r.Context(), h.timeout)
	defer cancel()
	attempt := provider.NewAttempt()
	target, err := h.provider.SignInURL(ctx, attempt)
	if err != nil {
		h.logger.ErrorContext(ctx, "cannot start a sign-in", "error", err)
		h.fail(w, r, http.StatusBadGateway, h.text.unavailable, returnURL)
		return
	}
	setCookie(w, open{attempt: attempt, returnURL: returnURL}.encode(), cookieLifetime)
	redirect(w, target)
}

func (h *Handler) completeSignIn(w http.ResponseWriter, r *http.Request) {
	deleteCookie(w)
	query := r.URL.Query()
	started, ok := readCookie(r)
	if !ok || query.Get("state") != started.attempt.State {
		h.fail(w, r, http.StatusBadRequest, h.text.expired, "")
		return
	}
	returnURL := h.returns.parse(started.returnURL)
	if reason := query.Get("error"); reason != "" || query.Get("code") == "" {
		h.logger.WarnContext(r.Context(), "the provider did not complete a sign-in", "error", shorten(reason),
			"description", shorten(query.Get("error_description")))
		h.fail(w, r, http.StatusForbidden, h.text.denied, returnURL)
		return
	}
	h.extendWriteTimeout(w, r)
	ctx, cancel := context.WithTimeout(r.Context(), h.timeout)
	defer cancel()
	member, err := h.provider.Complete(ctx, started.attempt, query.Get("code"))
	if err != nil {
		h.logger.ErrorContext(ctx, "cannot complete a sign-in", "error", err)
		h.fail(w, r, http.StatusBadGateway, h.text.unavailable, returnURL)
		return
	}
	if !slices.Contains(member.Groups, h.config.Group) {
		h.logger.WarnContext(ctx, "refused a sign-in: not in KNOCKIN_OIDC_GROUP",
			"owner", member.Subject, "name", member.Name, "groups", len(member.Groups))
		h.fail(w, r, http.StatusForbidden, h.text.notInGroup, returnURL)
		return
	}
	h.admit(w, r, member, returnURL)
}

// admit gives access to the address of this request. The phone can have a different one than at
// the start of the sign-in.
func (h *Handler) admit(w http.ResponseWriter, r *http.Request, member provider.Member, returnURL string) {
	address, problem := h.address(r)
	if h.config.Static.Contains(address) {
		redirect(w, orStart(returnURL))
		return
	}
	if problem != "" {
		h.logger.WarnContext(r.Context(), "refused to admit an address", "reason", problem,
			"forwarded_for", r.Header["X-Forwarded-For"], "owner", member.Subject, "name", member.Name)
		h.fail(w, r, http.StatusForbidden, problem, returnURL)
		return
	}
	prefix := household(address)
	// If the browser closes the connection, the file and the memory must not become different.
	if err := h.admissions.Admit(context.WithoutCancel(r.Context()), prefix, member.Subject, member.Name); err != nil {
		h.logger.ErrorContext(r.Context(), "cannot admit an address", "error", err)
		h.fail(w, r, http.StatusInternalServerError, h.text.notSaved, returnURL)
		return
	}
	h.logger.InfoContext(r.Context(), "admitted an address", "range", prefix.String(), "owner", member.Subject, "name", member.Name)
	redirect(w, orStart(returnURL))
}

// address returns the client address, and the reason why knockin cannot admit it.
func (h *Handler) address(r *http.Request) (address netip.Addr, problem string) {
	peer, ok := client.Peer(r.RemoteAddr)
	if !ok || !h.config.TrustedProxies.Contains(peer) {
		return netip.Addr{}, h.text.unknownAddress
	}
	address, ok = client.Forwarded(r.Header)
	switch {
	case !ok:
		return netip.Addr{}, h.text.unknownAddress
	case h.config.TrustedProxies.Contains(address):
		return address, h.text.hiddenAddress
	case !isPublic(address):
		return address, h.text.notPublic
	}
	return address, ""
}

// fail shows a message and a link to the start page. An automatic new start could loop. A button
// here would start a sign-in without the address and the warning of the start page.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, status int, message, returnURL string) {
	h.render(w, r, status, page{Paragraphs: []string{message}, Restart: startURL(returnURL)})
}

// extendWriteTimeout makes the time to answer longer than the one that the provider has.
func (h *Handler) extendWriteTimeout(w http.ResponseWriter, r *http.Request) {
	if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(writeTimeout)); err != nil {
		h.logger.DebugContext(r.Context(), "cannot extend the write timeout", "error", err)
	}
}

func readCookie(r *http.Request) (open, bool) {
	cookie, err := r.Cookie(cookieName)
	if err != nil {
		return open{}, false
	}
	return decode(cookie.Value)
}

func redirect(w http.ResponseWriter, target string) {
	w.Header().Set("Location", target)
	w.WriteHeader(http.StatusSeeOther)
}

func startURL(returnURL string) string {
	if returnURL == "" {
		return "/"
	}
	return "/?return=" + url.QueryEscape(returnURL)
}

func orStart(returnURL string) string {
	if returnURL == "" {
		return "/"
	}
	return returnURL
}

// shorten limits text from a request, because anyone can write it.
func shorten(text string) string {
	return text[:min(len(text), longestLogText)]
}
