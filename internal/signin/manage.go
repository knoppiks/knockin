package signin

import (
	"context"
	"net/http"
	"net/netip"
	"time"

	"github.com/knoppiks/knockin/internal/admission"
	"github.com/knoppiks/knockin/internal/ranges"
)

// entry is an admission on the page.
type entry struct {
	Range   string
	Details []string
}

func (h *Handler) showAdmissions(w http.ResponseWriter, r *http.Request) {
	member, ok := h.sessions.read(r)
	if !ok {
		h.render(w, r, http.StatusOK, page{
			Paragraphs: []string{h.text.manageSignIn}, Purpose: purposeManage, SignInLabel: h.text.signInToManage,
		})
		return
	}
	h.renderAdmissions(w, r, http.StatusOK, member)
}

// revoke ends an admission of the member in the session. The form names only the range, so a
// member cannot name the admission of someone else.
func (h *Handler) revoke(w http.ResponseWriter, r *http.Request) {
	member, ok := h.sessions.read(r)
	if !ok {
		redirect(w, "/admissions")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, longestForm)
	prefix, err := netip.ParsePrefix(r.PostFormValue("range"))
	if err != nil {
		h.renderAdmissions(w, r, http.StatusNotFound, member, h.text.notFound)
		return
	}
	// If the browser closes the connection, the file and the memory must not become different.
	key := admission.Key{Prefix: prefix, Owner: member.Subject}
	found, err := h.admissions.Revoke(context.WithoutCancel(r.Context()), key)
	if !found {
		h.renderAdmissions(w, r, http.StatusNotFound, member, h.text.notFound)
		return
	}
	h.logger.InfoContext(r.Context(), "revoked an admission", "range", prefix.String(), "owner", member.Subject, "name", member.Name)
	if err != nil {
		h.logger.ErrorContext(r.Context(), "cannot store a revocation", "error", err)
		h.renderAdmissions(w, r, http.StatusInternalServerError, member, h.text.revokedNotSaved)
		return
	}
	messages := []string{h.text.revoked(prefix.String())}
	if h.stillHasAccess(prefix) {
		messages = append(messages, h.text.stillAccess)
	}
	h.renderAdmissions(w, r, http.StatusOK, member, messages...)
}

// stillHasAccess tells whether a static range or another member gives prefix access.
func (h *Handler) stillHasAccess(prefix netip.Prefix) bool {
	_, admitted := h.admissions.Until(prefix.Addr())
	return admitted || h.config.Static.Overlaps(ranges.Ranges{prefix})
}

func (h *Handler) renderAdmissions(w http.ResponseWriter, r *http.Request, status int, member session, messages ...string) {
	address, _ := h.address(r)
	content := page{Paragraphs: append(messages, h.text.signedInAs(member.Name)), RevokeLabel: h.text.revoke}
	for _, owned := range h.admissions.OwnedBy(member.Subject) {
		details := []string{h.text.since(time.Since(owned.Created)), h.text.lasts(time.Until(owned.Expires))}
		if owned.Prefix.Contains(address) {
			details = append([]string{h.text.currentAddress}, details...)
		}
		content.Entries = append(content.Entries, entry{Range: owned.Prefix.String(), Details: details})
	}
	if len(content.Entries) == 0 {
		content.Paragraphs = append(content.Paragraphs, h.text.noAdmissions)
	}
	h.render(w, r, status, content)
}
