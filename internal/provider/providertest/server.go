// Package providertest runs a fake OpenID Connect provider that signs real tokens.
package providertest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/coreos/go-oidc/v3/oidc/oidctest"

	"github.com/knoppiks/knockin/internal/provider"
)

// The client that the server knows.
const (
	ClientID     = "knockin"
	ClientSecret = "secret of the client"
	RedirectURL  = "https://knockin.example.org/callback"
	keyID        = "key"
)

// Server is the fake provider. Change its fields before a sign-in.
type Server struct {
	URL string
	// IDToken and UserInfo replace or add claims. A nil value removes one.
	IDToken  map[string]any
	UserInfo map[string]any
	// AuthMethods is the metadata token_endpoint_auth_methods_supported. Nil: not sent.
	AuthMethods []string
	// WrongKey signs the ID token with a key that the server does not publish.
	WrongKey bool
	// UserInfoStatus is the status of the userinfo endpoint.
	UserInfoStatus int
	// Down makes the server answer 503 to all requests.
	Down bool
	// AuthMethod is the method that the last token request used.
	AuthMethod string

	keys     oidctest.Server
	key      *ecdsa.PrivateKey
	requests map[string]url.Values // By code.
}

// Start runs a server until the test ends.
func Start(t *testing.T) *Server {
	t.Helper()
	s := &Server{key: newKey(t), UserInfoStatus: http.StatusOK, requests: map[string]url.Values{}}
	s.keys.PublicKeys = []oidctest.PublicKey{{PublicKey: s.key.Public(), KeyID: keyID, Algorithm: oidc.ES256}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", s.serveMetadata)
	mux.Handle("GET /keys", &s.keys)
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) { s.serveToken(t, w, r) })
	mux.HandleFunc("GET /userinfo", s.serveUserInfo)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.Down {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	s.URL = server.URL
	return s
}

// Config returns the settings for a client of the server.
func (s *Server) Config() provider.Config {
	return provider.Config{
		Issuer: s.URL, ClientID: ClientID, ClientSecret: ClientSecret, RedirectURL: RedirectURL,
		Scopes: []string{"openid", "profile", "groups"}, GroupsClaim: "groups",
	}
}

// SignIn acts as a member who signs in on the page at signInURL. It returns the parameters of
// the callback.
func (s *Server) SignIn(t *testing.T, signInURL string) url.Values {
	t.Helper()
	parsed, err := url.Parse(signInURL)
	if err != nil {
		t.Fatal(err)
	}
	query := parsed.Query()
	code := rand.Text()
	s.requests[code] = query
	return url.Values{"code": {code}, "state": {query.Get("state")}}
}

func (s *Server) serveMetadata(w http.ResponseWriter, _ *http.Request) {
	metadata := map[string]any{
		"issuer":                                s.URL,
		"authorization_endpoint":                s.URL + "/authorize",
		"token_endpoint":                        s.URL + "/token",
		"userinfo_endpoint":                     s.URL + "/userinfo",
		"jwks_uri":                              s.URL + "/keys",
		"id_token_signing_alg_values_supported": []string{oidc.ES256},
	}
	if s.AuthMethods != nil {
		metadata["token_endpoint_auth_methods_supported"] = s.AuthMethods
	}
	writeJSON(w, http.StatusOK, metadata)
}

func (s *Server) serveToken(t *testing.T, w http.ResponseWriter, r *http.Request) {
	code := r.PostFormValue("code")
	request, ok := s.requests[code]
	delete(s.requests, code)
	challenge := sha256.Sum256([]byte(r.PostFormValue("code_verifier")))
	if !ok || !s.authenticate(r) || r.PostFormValue("redirect_uri") != RedirectURL ||
		request.Get("code_challenge_method") != "S256" ||
		request.Get("code_challenge") != base64.RawURLEncoding.EncodeToString(challenge[:]) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_grant", "private": "in the body"})
		return
	}
	claims, err := json.Marshal(merge(map[string]any{
		"iss": s.URL, "aud": ClientID, "sub": "ada", "nonce": request.Get("nonce"),
		"iat": time.Now().Unix(), "exp": time.Now().Add(time.Minute).Unix(),
		"preferred_username": "Ada", "groups": []string{"household"},
	}, s.IDToken))
	if err != nil {
		t.Error(err)
	}
	key := s.key
	if s.WrongKey {
		key = newKey(t)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token": "access", "token_type": "Bearer",
		"id_token": oidctest.SignIDToken(key, keyID, oidc.ES256, string(claims)),
	})
}

func (s *Server) authenticate(r *http.Request) bool {
	if id, secret, ok := r.BasicAuth(); ok {
		s.AuthMethod = "client_secret_basic"
		secret, err := url.QueryUnescape(secret)
		return err == nil && id == ClientID && secret == ClientSecret
	}
	s.AuthMethod = "client_secret_post"
	return r.PostFormValue("client_id") == ClientID && r.PostFormValue("client_secret") == ClientSecret
}

func (s *Server) serveUserInfo(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer access" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	writeJSON(w, s.UserInfoStatus, merge(map[string]any{"sub": "ada"}, s.UserInfo))
}

func merge(claims, changes map[string]any) map[string]any {
	for name, value := range changes {
		if value == nil {
			delete(claims, name)
		} else {
			claims[name] = value
		}
	}
	return claims
}

func newKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
