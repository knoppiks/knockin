// Package provider signs members in with an OpenID Connect provider.
package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

// The library reads the signing keys without the context of the request, so the HTTP client
// needs its own limit.
const requestTimeout = 7 * time.Second

// Config describes the provider and the client of knockin there.
type Config struct {
	Issuer       string
	ClientID     string
	ClientSecret string
	RedirectURL  string
	Scopes       []string
	GroupsClaim  string
}

// Attempt holds the random values of one sign-in. The browser keeps them until the callback.
type Attempt struct {
	State    string
	Nonce    string
	Verifier string
}

// NewAttempt returns new random values.
func NewAttempt() Attempt {
	// GenerateVerifier returns 32 random bytes as text, which is right for all three.
	return Attempt{State: oauth2.GenerateVerifier(), Nonce: oauth2.GenerateVerifier(), Verifier: oauth2.GenerateVerifier()}
}

// Member is a person that the provider confirmed.
type Member struct {
	Subject string
	Name    string // For display only.
	Groups  []string
}

// Provider is a client of an OpenID Connect provider.
type Provider struct {
	config Config
	http   *http.Client

	mu         sync.Mutex
	discovered *endpoints
}

type endpoints struct {
	provider *oidc.Provider
	verifier *oidc.IDTokenVerifier
	oauth    oauth2.Config
}

// New returns a Provider. It does not connect: the provider can start later than knockin.
func New(config Config) *Provider {
	return &Provider{config: config, http: &http.Client{Timeout: requestTimeout}}
}

// SignInURL returns the page of the provider on which the member signs in.
func (p *Provider) SignInURL(ctx context.Context, attempt Attempt) (string, error) {
	e, err := p.discover(ctx)
	if err != nil {
		return "", err
	}
	return e.oauth.AuthCodeURL(attempt.State, oidc.Nonce(attempt.Nonce), oauth2.S256ChallengeOption(attempt.Verifier)), nil
}

// Complete exchanges the code from the callback for the identity of the member.
func (p *Provider) Complete(ctx context.Context, attempt Attempt, code string) (Member, error) {
	e, err := p.discover(ctx)
	if err != nil {
		return Member{}, err
	}
	ctx = oidc.ClientContext(ctx, p.http)
	token, err := e.oauth.Exchange(ctx, code, oauth2.VerifierOption(attempt.Verifier))
	if err != nil {
		return Member{}, fmt.Errorf("exchange the code: %w", withoutBody(err))
	}
	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok {
		return Member{}, errors.New("the provider sent no ID token")
	}
	idToken, err := e.verifier.Verify(ctx, rawIDToken)
	if err != nil {
		return Member{}, fmt.Errorf("verify the ID token: %w", err)
	}
	if idToken.Nonce != attempt.Nonce {
		return Member{}, errors.New("the ID token is for a different sign-in: the nonce is wrong")
	}
	if idToken.Subject == "" {
		return Member{}, errors.New("the ID token has no sub")
	}
	return p.member(ctx, e, idToken, token)
}

// member reads the claims that some providers send only through the userinfo endpoint.
func (p *Provider) member(ctx context.Context, e *endpoints, idToken *oidc.IDToken, token *oauth2.Token) (Member, error) {
	var idClaims claims
	if err := idToken.Claims(&idClaims); err != nil {
		return Member{}, fmt.Errorf("read the ID token: %w", err)
	}
	groups, err := idClaims.groups(p.config.GroupsClaim)
	if err != nil {
		return Member{}, err
	}
	name := idClaims.text("preferred_username")
	if groups == nil || name == "" {
		info, err := userInfo(ctx, e, idToken.Subject, token)
		if err != nil && groups == nil {
			return Member{}, err
		}
		if groups == nil {
			if groups, err = info.groups(p.config.GroupsClaim); err != nil {
				return Member{}, err
			}
		}
		name = firstText(name, info.text("preferred_username"), idClaims.text("name"), info.text("name"), idToken.Subject)
	}
	return Member{Subject: idToken.Subject, Name: name, Groups: groups}, nil
}

func userInfo(ctx context.Context, e *endpoints, subject string, token *oauth2.Token) (claims, error) {
	info, err := e.provider.UserInfo(ctx, oauth2.StaticTokenSource(token))
	if err != nil {
		return nil, fmt.Errorf("read the userinfo: %w", err)
	}
	if info.Subject != subject {
		return nil, errors.New("the userinfo is for a different member than the ID token")
	}
	var infoClaims claims
	if err := info.Claims(&infoClaims); err != nil {
		return nil, fmt.Errorf("read the userinfo: %w", err)
	}
	return infoClaims, nil
}

// discover reads the metadata of the provider until it succeeds once.
func (p *Provider) discover(ctx context.Context) (*endpoints, error) {
	p.mu.Lock()
	known := p.discovered
	p.mu.Unlock()
	if known != nil {
		return known, nil
	}
	provider, err := oidc.NewProvider(oidc.ClientContext(ctx, p.http), p.config.Issuer)
	if err != nil {
		return nil, fmt.Errorf("read the metadata of the provider: %w", err)
	}
	endpoint := provider.Endpoint()
	if endpoint.AuthStyle, err = authStyle(provider); err != nil {
		return nil, err
	}
	discovered := &endpoints{
		provider: provider,
		verifier: provider.Verifier(&oidc.Config{ClientID: p.config.ClientID}),
		oauth: oauth2.Config{
			ClientID:     p.config.ClientID,
			ClientSecret: p.config.ClientSecret,
			RedirectURL:  p.config.RedirectURL,
			Scopes:       p.config.Scopes,
			Endpoint:     endpoint,
		},
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.discovered = discovered
	return discovered, nil
}

// authStyle never lets the library try both styles, because a code is valid only once.
func authStyle(provider *oidc.Provider) (oauth2.AuthStyle, error) {
	var metadata struct {
		Methods []string `json:"token_endpoint_auth_methods_supported"`
	}
	if err := provider.Claims(&metadata); err != nil {
		return 0, fmt.Errorf("read the metadata of the provider: %w", err)
	}
	if !slices.Contains(metadata.Methods, "client_secret_basic") && slices.Contains(metadata.Methods, "client_secret_post") {
		return oauth2.AuthStyleInParams, nil
	}
	return oauth2.AuthStyleInHeader, nil
}

// withoutBody keeps the response of the token endpoint out of the log.
func withoutBody(err error) error {
	var retrieve *oauth2.RetrieveError
	if errors.As(err, &retrieve) && retrieve.Response != nil {
		return fmt.Errorf("the provider answered %s: %q %q",
			retrieve.Response.Status, retrieve.ErrorCode, retrieve.ErrorDescription)
	}
	return err
}

type claims map[string]json.RawMessage

// text returns an empty text if the claim is missing or not a text.
func (c claims) text(name string) string {
	var value string
	if err := json.Unmarshal(c[name], &value); err != nil {
		return ""
	}
	return value
}

// groups returns nil if the claim is missing. Some providers send a single group as a text.
func (c claims) groups(name string) ([]string, error) {
	raw, ok := c[name]
	if !ok || string(raw) == "null" {
		return nil, nil
	}
	groups := []string{}
	if err := json.Unmarshal(raw, &groups); err == nil {
		return groups, nil
	}
	var group string
	if err := json.Unmarshal(raw, &group); err != nil {
		return nil, fmt.Errorf("the claim %q is not a list of texts", name)
	}
	return []string{group}, nil
}

func firstText(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
