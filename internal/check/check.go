// Package check decides whether the request that a reverse proxy asks about can pass.
package check

import (
	"log/slog"
	"net/http"
	"net/netip"
	"time"

	"github.com/knoppiks/knockin/internal/client"
	"github.com/knoppiks/knockin/internal/ranges"
)

const untrustedPeerLogInterval = time.Minute

// Admissions knows the addresses that members admitted. Use tells whether address is one of
// them, and records its use. Each request calls it, so it must be fast.
type Admissions interface {
	Use(address netip.Addr) bool
}

// Handler answers 200 if the client address is in a static range or admitted. If not, it sends
// a page load in a browser to the sign-in, and answers 403 in all other cases.
type Handler struct {
	trustedProxies ranges.Ranges
	static         ranges.Ranges
	admissions     Admissions
	signInURL      string
	logger         *slog.Logger
	untrustedLog   *throttle
}

// NewHandler returns a Handler that reads the client address only from trustedProxies. An empty
// signInURL turns off the redirect to the sign-in.
func NewHandler(trustedProxies, static ranges.Ranges, admissions Admissions, signInURL string, logger *slog.Logger) *Handler {
	return &Handler{
		trustedProxies: trustedProxies,
		static:         static,
		admissions:     admissions,
		signInURL:      signInURL,
		logger:         logger,
		untrustedLog:   newThrottle(untrustedPeerLogInterval, time.Now),
	}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	peer, ok := client.Peer(r.RemoteAddr)
	if !ok || !h.trustedProxies.Contains(peer) {
		h.logUntrustedPeer(r)
		w.WriteHeader(http.StatusForbidden)
		return
	}
	if h.admits(r) {
		w.WriteHeader(http.StatusOK)
		return
	}
	h.logRefusal(r)
	if h.signInURL != "" && isPageLoad(r.Header) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Location", signInLocation(h.signInURL, r.Header))
		w.WriteHeader(http.StatusSeeOther)
		return
	}
	w.WriteHeader(http.StatusForbidden)
}

func (h *Handler) admits(r *http.Request) bool {
	address, ok := client.Forwarded(r.Header)
	return ok && (h.static.Contains(address) || h.admissions.Use(address))
}

// logRefusal checks the level first, because the arguments of the log call allocate.
func (h *Handler) logRefusal(r *http.Request) {
	if h.logger.Enabled(r.Context(), slog.LevelDebug) {
		h.logger.DebugContext(r.Context(), "refused a client that is not admitted",
			"forwarded_for", r.Header["X-Forwarded-For"])
	}
}

func (h *Handler) logUntrustedPeer(r *http.Request) {
	if suppressed, ok := h.untrustedLog.allow(); ok {
		h.logger.WarnContext(r.Context(), "refused a peer that is not in KNOCKIN_TRUSTED_PROXIES",
			"peer", r.RemoteAddr, "suppressed", suppressed)
	}
}
