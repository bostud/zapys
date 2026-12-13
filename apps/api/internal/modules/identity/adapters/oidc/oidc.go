package oidc

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	gooidc "github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/bostud/zapys/apps/api/internal/modules/identity/domain"
)

// Config describes the OAuth client registered at the provider.
type Config struct {
	// IssuerURL is the issuer as browsers reach it (https://accounts.google.com).
	IssuerURL string
	// BackchannelURL, if set, is where the API itself reaches the provider
	// (discovery, token, JWKS). The browser-facing authorization endpoint is
	// rewritten from it to IssuerURL's origin. Used only inside docker compose.
	BackchannelURL string
	ClientID       string
	ClientSecret   string
	RedirectURL    string
}

// Provider implements app.Provider. Discovery happens on first use and is
// retried until it succeeds, so the API starts even if the provider is down.
type Provider struct {
	cfg    Config
	client *http.Client

	mu       sync.Mutex
	oauth    *oauth2.Config
	verifier *gooidc.IDTokenVerifier
}

func New(cfg Config) *Provider {
	return &Provider{cfg: cfg, client: &http.Client{Timeout: 10 * time.Second}}
}

func (p *Provider) init(ctx context.Context) (*oauth2.Config, *gooidc.IDTokenVerifier, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.oauth != nil {
		return p.oauth, p.verifier, nil
	}
	discoveryURL := p.cfg.IssuerURL
	if p.cfg.BackchannelURL != "" {
		discoveryURL = p.cfg.BackchannelURL
	}
	provider, err := gooidc.NewProvider(gooidc.ClientContext(ctx, p.client), discoveryURL)
	if err != nil {
		return nil, nil, fmt.Errorf("oidc discovery: %w", err)
	}
	endpoint := provider.Endpoint()
	if p.cfg.BackchannelURL != "" {
		endpoint.AuthURL = rebase(endpoint.AuthURL, p.cfg.BackchannelURL, p.cfg.IssuerURL)
	}
	p.oauth = &oauth2.Config{
		ClientID: p.cfg.ClientID, ClientSecret: p.cfg.ClientSecret, RedirectURL: p.cfg.RedirectURL,
		Endpoint: endpoint, Scopes: []string{gooidc.ScopeOpenID, "email", "profile"},
	}
	p.verifier = provider.Verifier(&gooidc.Config{ClientID: p.cfg.ClientID})
	return p.oauth, p.verifier, nil
}

// rebase moves raw from from's origin to to's origin, keeping its path.
func rebase(raw, from, to string) string {
	f, err1 := url.Parse(from)
	t, err2 := url.Parse(to)
	u, err3 := url.Parse(raw)
	if err1 != nil || err2 != nil || err3 != nil || u.Host != f.Host {
		return raw
	}
	u.Scheme, u.Host = t.Scheme, t.Host
	return u.String()
}

func (p *Provider) AuthCodeURL(ctx context.Context, state, nonce, verifier string) (string, error) {
	oauth, _, err := p.init(ctx)
	if err != nil {
		return "", err
	}
	return oauth.AuthCodeURL(state, gooidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier)), nil
}

type claims struct {
	Email         string       `json:"email"`
	EmailVerified flexibleBool `json:"email_verified"`
	Name          string       `json:"name"`
	Picture       string       `json:"picture"`
}

// flexibleBool accepts true and "true": providers differ in how they encode it.
type flexibleBool bool

func (b *flexibleBool) UnmarshalJSON(data []byte) error {
	s := strings.Trim(string(data), `"`)
	*b = flexibleBool(s == "true")
	return nil
}

func (p *Provider) Exchange(ctx context.Context, code, verifier, nonce string) (domain.Profile, error) {
	oauth, idVerifier, err := p.init(ctx)
	if err != nil {
		return domain.Profile{}, err
	}
	ctx = gooidc.ClientContext(ctx, p.client)
	tok, err := oauth.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return domain.Profile{}, fmt.Errorf("exchange code: %w", err)
	}
	raw, ok := tok.Extra("id_token").(string)
	if !ok || raw == "" {
		return domain.Profile{}, errors.New("token response without id_token")
	}
	idToken, err := idVerifier.Verify(ctx, raw) // signature, iss, aud, exp
	if err != nil {
		return domain.Profile{}, fmt.Errorf("verify id token: %w", err)
	}
	if idToken.Nonce != nonce {
		return domain.Profile{}, errors.New("verify id token: nonce mismatch")
	}
	var c claims
	if err := idToken.Claims(&c); err != nil {
		return domain.Profile{}, fmt.Errorf("decode id token claims: %w", err)
	}
	return domain.Profile{
		Subject: idToken.Subject, Email: c.Email, EmailVerified: bool(c.EmailVerified),
		Name: c.Name, AvatarURL: c.Picture,
	}, nil
}
