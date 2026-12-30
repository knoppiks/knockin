package check

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRedirectToSignIn(t *testing.T) {
	const signIn = "https://knockin.example.org"
	const toService = signIn + "/?return=https%3A%2F%2Ftv.example.org%2Ffilms%3Fid%3D1%26sort%3Da"
	type headers map[string]string
	tests := []struct {
		name    string
		signIn  string
		peer    string
		client  string
		headers headers
		want    string // Empty: 403.
	}{
		{"page load", signIn, "", "", nil, toService},
		{"page load without Sec-Fetch", signIn, "", "", headers{"Sec-Fetch-Mode": "", "Sec-Fetch-Dest": ""}, toService},
		{"no original URL", signIn, "", "", headers{"X-Forwarded-Host": ""}, signIn + "/"},
		{"unknown address", signIn, "", "unknown", nil, toService},
		{"sign-in is off", "", "", "", nil, ""},
		{"untrusted peer", signIn, "203.0.113.9:1", "", nil, ""},
		{"POST", signIn, "", "", headers{"X-Forwarded-Method": "POST"}, ""},
		{"no method", signIn, "", "", headers{"X-Forwarded-Method": ""}, ""},
		{"fetch in a page", signIn, "", "", headers{"Sec-Fetch-Mode": "cors", "Sec-Fetch-Dest": "empty"}, ""},
		{"frame", signIn, "", "", headers{"Sec-Fetch-Dest": "iframe"}, ""},
		{"app", signIn, "", "", headers{"Sec-Fetch-Mode": "", "Sec-Fetch-Dest": "", "Accept": "*/*"}, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			handler := NewHandler(mustParse(t, "198.51.100.1"), nil, admitted{}, test.signIn, slog.New(slog.DiscardHandler))
			request := newRequest("198.51.100.1:4711", "203.0.113.7")
			for name, value := range map[string]string{
				"X-Forwarded-Method": "GET", "X-Forwarded-Proto": "https", "X-Forwarded-Host": "tv.example.org",
				"X-Forwarded-Uri": "/films?id=1&sort=a", "Accept": "text/html,*/*",
				"Sec-Fetch-Mode": "navigate", "Sec-Fetch-Dest": "document",
			} {
				request.Header.Set(name, value)
			}
			for name, value := range test.headers {
				if request.Header.Set(name, value); value == "" {
					request.Header.Del(name)
				}
			}
			if test.peer != "" {
				request.RemoteAddr = test.peer
			}
			if test.client != "" {
				request.Header.Set("X-Forwarded-For", test.client)
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			status := http.StatusSeeOther
			if test.want == "" {
				status = http.StatusForbidden
			}
			if response.Code != status || response.Header().Get("Location") != test.want {
				t.Errorf("answer = %d %q, want %d %q", response.Code, response.Header().Get("Location"), status, test.want)
			}
			if test.want != "" && response.Header().Get("Cache-Control") != "no-store" {
				t.Error("a browser can cache the redirect")
			}
		})
	}
}
