package oidc_test

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/identity/adapters/oidc"
	"github.com/bostud/zapys/apps/api/internal/modules/identity/domain"
	"github.com/bostud/zapys/apps/api/internal/testinfra"
)

var ctx = context.Background()

const redirectURI = "http://localhost:5173/api/auth/google/callback"

func olena() testinfra.IDClaims {
	return testinfra.IDClaims{
		Subject: "google-123", Email: "olena@example.com", EmailVerified: true,
		Name: "Олена Коваль", Picture: "https://lh3.example/a.png",
	}
}

func newProvider(fake *testinfra.OIDCProvider) *oidc.Provider {
	return oidc.New(oidc.Config{
		IssuerURL: fake.Issuer, ClientID: fake.ClientID, ClientSecret: fake.ClientSecret, RedirectURL: redirectURI,
	})
}

// signIn runs authorization and returns the code the provider sent back.
func signIn(t *testing.T, fake *testinfra.OIDCProvider, p *oidc.Provider, c testinfra.IDClaims, nonce, verifier string) string {
	t.Helper()
	authURL, err := p.AuthCodeURL(ctx, "state-1", nonce, verifier)
	if err != nil {
		t.Fatalf("AuthCodeURL: %v", err)
	}
	cb := fake.Authorize(t, authURL, c)
	if cb.Get("state") != "state-1" {
		t.Fatalf("state not forwarded: %v", cb)
	}
	return cb.Get("code")
}

func TestAuthCodeURL_RequestsCodeWithPKCEAndNonce(t *testing.T) {
	fake := testinfra.NewOIDCProvider(t)
	authURL, err := newProvider(fake).AuthCodeURL(ctx, "state-1", "nonce-1", "verifier-verifier-verifier-verifier-verifier")
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(authURL)
	q := u.Query()
	if !strings.HasPrefix(authURL, fake.Issuer+"/authorize?") || q.Get("nonce") != "nonce-1" ||
		q.Get("redirect_uri") != redirectURI || q.Get("client_id") != fake.ClientID {
		t.Fatalf("authorization URL = %s", authURL)
	}
	if q.Get("code_challenge") == "" || strings.Contains(authURL, "verifier-verifier") {
		t.Fatal("must send the S256 challenge, never the verifier")
	}
}

func TestExchange_ValidTokenGivesProfile(t *testing.T) {
	fake := testinfra.NewOIDCProvider(t)
	p := newProvider(fake)
	verifier := strings.Repeat("v", 43)
	code := signIn(t, fake, p, olena(), "nonce-1", verifier)

	got, err := p.Exchange(ctx, code, verifier, "nonce-1")
	if err != nil {
		t.Fatalf("Exchange: %v", err)
	}
	want := domain.Profile{
		Subject: "google-123", Email: "olena@example.com", EmailVerified: true,
		Name: "Олена Коваль", AvatarURL: "https://lh3.example/a.png",
	}
	if got != want {
		t.Fatalf("profile = %+v, want %+v", got, want)
	}
}

func TestExchange_UnverifiedEmailIsReportedNotRejected(t *testing.T) {
	fake := testinfra.NewOIDCProvider(t)
	p := newProvider(fake)
	c := olena()
	c.EmailVerified = false
	verifier := strings.Repeat("v", 43)

	got, err := p.Exchange(ctx, signIn(t, fake, p, c, "n", verifier), verifier, "n")
	if err != nil || got.EmailVerified {
		t.Fatalf("got %+v, %v: the use case decides about unverified emails", got, err)
	}
}

func TestExchange_RejectsBadTokens(t *testing.T) {
	cases := map[string]func(c *testinfra.IDClaims){
		"foreign signature": func(c *testinfra.IDClaims) { c.ForeignKey = true },
		"wrong audience":    func(c *testinfra.IDClaims) { c.Audience = "someone-else" },
		"expired":           func(c *testinfra.IDClaims) { c.ExpiresIn = -time.Minute },
		"wrong issuer":      func(c *testinfra.IDClaims) { c.WrongIssuer = true },
		"nonce mismatch":    func(c *testinfra.IDClaims) { c.Nonce = "replayed-nonce" },
	}
	for name, tamper := range cases {
		t.Run(name, func(t *testing.T) {
			fake := testinfra.NewOIDCProvider(t)
			p := newProvider(fake)
			c := olena()
			tamper(&c)
			verifier := strings.Repeat("v", 43)
			if _, err := p.Exchange(ctx, signIn(t, fake, p, c, "nonce-1", verifier), verifier, "nonce-1"); err == nil {
				t.Fatal("bad ID token accepted")
			}
		})
	}
}

func TestExchange_RejectsWrongVerifierAndReusedCode(t *testing.T) {
	fake := testinfra.NewOIDCProvider(t)
	p := newProvider(fake)
	verifier := strings.Repeat("v", 43)
	code := signIn(t, fake, p, olena(), "n", verifier)

	if _, err := p.Exchange(ctx, code, strings.Repeat("x", 43), "n"); err == nil {
		t.Fatal("wrong PKCE verifier accepted")
	}
	code = signIn(t, fake, p, olena(), "n", verifier)
	if _, err := p.Exchange(ctx, code, verifier, "n"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Exchange(ctx, code, verifier, "n"); err == nil {
		t.Fatal("reused code accepted")
	}
}

func TestBackchannel_BrowserUsesIssuerHostServerUsesBackchannel(t *testing.T) {
	fake := testinfra.NewOIDCProvider(t)
	p := oidc.New(oidc.Config{
		IssuerURL:      "http://localhost:8081/default", // what browsers reach
		BackchannelURL: fake.Issuer,                     // what the API reaches
		ClientID:       fake.ClientID, ClientSecret: fake.ClientSecret, RedirectURL: redirectURI,
	})
	verifier := strings.Repeat("v", 43)
	authURL, err := p.AuthCodeURL(ctx, "state-1", "n", verifier)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(authURL, "http://localhost:8081/default/authorize?") {
		t.Fatalf("browser must be sent to the public issuer host: %s", authURL)
	}
	code := fake.Authorize(t, authURL, olena()).Get("code")
	if _, err := p.Exchange(ctx, code, verifier, "n"); err != nil {
		t.Fatalf("exchange through backchannel: %v", err)
	}
}

func TestDiscoveryIsLazy(t *testing.T) {
	p := oidc.New(oidc.Config{IssuerURL: "http://127.0.0.1:1/default", ClientID: "c", ClientSecret: "s", RedirectURL: redirectURI})
	if _, err := p.AuthCodeURL(ctx, "s", "n", strings.Repeat("v", 43)); err == nil {
		t.Fatal("unreachable provider must fail the sign-in, not construction")
	}
}
