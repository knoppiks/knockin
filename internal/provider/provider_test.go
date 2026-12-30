package provider_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/knoppiks/knockin/internal/provider"
	"github.com/knoppiks/knockin/internal/provider/providertest"
)

func signIn(t *testing.T, server *providertest.Server, config provider.Config) (provider.Member, error) {
	t.Helper()
	p := provider.New(config)
	attempt := provider.NewAttempt()
	target, err := p.SignInURL(t.Context(), attempt)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(target, server.URL+"/authorize?") || !strings.Contains(target, "scope=openid+profile+groups") {
		t.Errorf("SignInURL() = %s", target)
	}
	return p.Complete(t.Context(), attempt, server.SignIn(t, target).Get("code"))
}

func TestComplete(t *testing.T) {
	type claims = map[string]any
	household := []string{"household"}
	tests := []struct {
		name              string
		idToken, userInfo claims
		status            int
		want              provider.Member
	}{
		{"all in the ID token", nil, nil, 500, provider.Member{Subject: "ada", Name: "Ada", Groups: household}},
		{"groups in the userinfo", claims{"groups": nil}, claims{"groups": household}, 200,
			provider.Member{Subject: "ada", Name: "Ada", Groups: household}},
		{"all in the userinfo", claims{"groups": nil, "preferred_username": nil},
			claims{"groups": household, "preferred_username": "Ada L."}, 200,
			provider.Member{Subject: "ada", Name: "Ada L.", Groups: household}},
		{"the ID token wins", nil, claims{"groups": []string{"admins"}}, 200,
			provider.Member{Subject: "ada", Name: "Ada", Groups: household}},
		{"empty groups in the ID token win", claims{"groups": []string{}}, claims{"groups": household}, 200,
			provider.Member{Subject: "ada", Name: "Ada", Groups: []string{}}},
		{"one group as a text", claims{"groups": "household"}, nil, 200,
			provider.Member{Subject: "ada", Name: "Ada", Groups: household}},
		{"no groups", claims{"groups": nil}, nil, 200, provider.Member{Subject: "ada", Name: "Ada"}},
		{"other name", claims{"preferred_username": nil, "name": "Ada Lovelace"}, nil, 200,
			provider.Member{Subject: "ada", Name: "Ada Lovelace", Groups: household}},
		{"no name, and no userinfo", claims{"preferred_username": nil}, nil, 500,
			provider.Member{Subject: "ada", Name: "ada", Groups: household}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := providertest.Start(t)
			server.IDToken, server.UserInfo, server.UserInfoStatus = test.idToken, test.userInfo, test.status
			got, err := signIn(t, server, server.Config())
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, test.want) {
				t.Errorf("Complete() = %+v, want %+v", got, test.want)
			}
		})
	}
}

func TestCompleteRefuses(t *testing.T) {
	type claims = map[string]any
	tests := []struct {
		name  string
		setup func(*providertest.Server)
	}{
		{"wrong nonce", func(s *providertest.Server) { s.IDToken = claims{"nonce": "other"} }},
		{"no nonce", func(s *providertest.Server) { s.IDToken = claims{"nonce": nil} }},
		{"wrong issuer", func(s *providertest.Server) { s.IDToken = claims{"iss": "https://example.net"} }},
		{"wrong audience", func(s *providertest.Server) { s.IDToken = claims{"aud": "other"} }},
		{"expired", func(s *providertest.Server) { s.IDToken = claims{"exp": time.Now().Add(-time.Hour).Unix()} }},
		{"no sub", func(s *providertest.Server) { s.IDToken = claims{"sub": nil} }},
		{"wrong key", func(s *providertest.Server) { s.WrongKey = true }},
		{"numbers as groups", func(s *providertest.Server) { s.IDToken = claims{"groups": []int{1}} }},
		{"userinfo of someone else", func(s *providertest.Server) {
			s.IDToken = claims{"groups": nil}
			s.UserInfo = claims{"sub": "bob", "groups": []string{"household"}}
		}},
		{"no groups, and no userinfo", func(s *providertest.Server) {
			s.IDToken = claims{"groups": nil}
			s.UserInfoStatus = 500
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := providertest.Start(t)
			test.setup(server)
			if member, err := signIn(t, server, server.Config()); err == nil {
				t.Errorf("Complete() = %+v, want an error", member)
			}
		})
	}
}

func TestCompleteNeedsTheVerifierAndAnUnusedCode(t *testing.T) {
	server := providertest.Start(t)
	p := provider.New(server.Config())
	attempt := provider.NewAttempt()
	target, err := p.SignInURL(t.Context(), attempt)
	if err != nil {
		t.Fatal(err)
	}
	other := attempt
	other.Verifier = provider.NewAttempt().Verifier
	_, err = p.Complete(t.Context(), other, server.SignIn(t, target).Get("code"))
	if err == nil || !strings.Contains(err.Error(), "invalid_grant") || strings.Contains(err.Error(), "in the body") {
		t.Errorf("wrong verifier: error = %v, want invalid_grant without the body", err)
	}
	code := server.SignIn(t, target).Get("code")
	if _, err := p.Complete(t.Context(), attempt, code); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Complete(t.Context(), attempt, code); err == nil {
		t.Error("a used code was accepted")
	}
}

func TestClientAuthentication(t *testing.T) {
	tests := map[string][]string{
		"client_secret_basic": nil,
		"client_secret_post":  {"client_secret_post", "private_key_jwt"},
	}
	for want, methods := range tests {
		server := providertest.Start(t)
		server.AuthMethods = methods
		if _, err := signIn(t, server, server.Config()); err != nil || server.AuthMethod != want {
			t.Errorf("methods %v: used %s (%v), want %s", methods, server.AuthMethod, err, want)
		}
	}
	server := providertest.Start(t)
	server.AuthMethods = []string{"client_secret_post", "client_secret_basic"}
	if _, err := signIn(t, server, server.Config()); err != nil || server.AuthMethod != "client_secret_basic" {
		t.Errorf("both methods: used %s (%v), want client_secret_basic", server.AuthMethod, err)
	}
}

func TestProviderCanStartLater(t *testing.T) {
	server := providertest.Start(t)
	server.Down = true
	p := provider.New(server.Config())
	if _, err := p.SignInURL(t.Context(), provider.NewAttempt()); err == nil {
		t.Error("SignInURL() returned no error")
	}
	server.Down = false
	if _, err := p.SignInURL(t.Context(), provider.NewAttempt()); err != nil {
		t.Errorf("SignInURL() after the start of the provider: %v", err)
	}
}
