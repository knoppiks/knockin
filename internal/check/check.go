// Package check decides whether the request that a reverse proxy asks about can pass.
package check

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/knoppiks/knockin/internal/ranges"
)

const untrustedPeerLogInterval = time.Minute

// Handler answers 200 if the client address is in a static range, and 403 in all other cases.
type Handler struct {
	trustedProxies ranges.Ranges
	static         ranges.Ranges
	logger         *slog.Logger
	untrustedLog   *throttle
}

// NewHandler returns a Handler that reads the client address only from trustedProxies.
func NewHandler(trustedProxies, static ranges.Ranges, logger *slog.Logger) *Handler {
	return &Handler{
		trustedProxies: trustedProxies,
		static:         static,
		logger:         logger,
		untrustedLog:   newThrottle(untrustedPeerLogInterval, time.Now),
	}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h.admits(r) {
		w.WriteHeader(http.StatusOK)
		return
	}
	w.WriteHeader(http.StatusForbidden)
}

func (h *Handler) admits(r *http.Request) bool {
	peer, ok := peerAddress(r.RemoteAddr)
	if !ok || !h.trustedProxies.Contains(peer) {
		h.logUntrustedPeer(r)
		return false
	}
	client, ok := clientAddress(r.Header)
	if !ok || !h.static.Contains(client) {
		h.logRefusal(r)
		return false
	}
	return true
}

// logRefusal checks the level first, because the arguments of the log call allocate.
func (h *Handler) logRefusal(r *http.Request) {
	if h.logger.Enabled(r.Context(), slog.LevelDebug) {
		h.logger.DebugContext(r.Context(), "refused a client that is not in KNOCKIN_STATIC",
			"forwarded_for", r.Header["X-Forwarded-For"])
	}
}

func (h *Handler) logUntrustedPeer(r *http.Request) {
	if suppressed, ok := h.untrustedLog.allow(); ok {
		h.logger.WarnContext(r.Context(), "refused a peer that is not in KNOCKIN_TRUSTED_PROXIES",
			"peer", r.RemoteAddr, "suppressed", suppressed)
	}
}
