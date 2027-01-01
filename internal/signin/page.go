package signin

import (
	"bytes"
	_ "embed" // For the page and the style sheet.
	"html/template"
	"net/http"
)

var (
	//go:embed page.html
	pageSource string
	//go:embed style.css
	styleSheet []byte

	pageTemplate = template.Must(template.New("page").Parse(pageSource))
)

// There is no form-action: browsers apply it also to the redirects after a form, and the
// provider can redirect to hosts that knockin does not know.
const contentSecurityPolicy = "default-src 'none'; style-src 'self'; base-uri 'none'; frame-ancestors 'none'"

// page is the content of the only template. Empty parts do not show.
type page struct {
	Language      string
	Title         string
	AddressLabel  string
	Address       string
	Paragraphs    []string
	ContinueLabel string
	Continue      string
	RestartLabel  string
	Restart       string
	Entries       []entry
	RevokeLabel   string
	SignInLabel   string
	Purpose       purpose
	Return        string
	ManageLabel   string
}

func setHeaders(header http.Header) {
	header.Set("Content-Security-Policy", contentSecurityPolicy)
	// With no-referrer, browsers would send "Origin: null" with the form.
	header.Set("Referrer-Policy", "same-origin")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Cache-Control", "no-store")
}

func (h *Handler) render(w http.ResponseWriter, r *http.Request, status int, content page) {
	content.Language, content.Title = h.text.language, h.text.title
	content.AddressLabel, content.ContinueLabel = h.text.yourAddress, h.text.continueToPage
	content.RestartLabel = h.text.startAgain
	var body bytes.Buffer
	if err := pageTemplate.Execute(&body, content); err != nil {
		h.logger.ErrorContext(r.Context(), "cannot render the page", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(body.Bytes())
}

func serveStyle(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	_, _ = w.Write(styleSheet)
}
