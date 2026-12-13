package testinfra

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	jose "github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

// IDClaims is what the fake provider asserts about the signed-in account.
type IDClaims struct {
	Subject       string
	Email         string
	EmailVerified bool
	Name          string
	Picture       string

	// Tampering knobs for negative tests; zero values mean "issue correctly".
	Audience    string        // overrides aud
	Nonce       string        // overrides the nonce from the authorization request
	ExpiresIn   time.Duration // default 1h; negative = already expired
	ForeignKey  bool          // sign with a key that is not in the JWKS
	WrongIssuer bool
}

// OIDCProvider is a minimal OpenID Connect provider for tests: discovery,
// JWKS, authorization-code + PKCE token endpoint and RS256 ID tokens.
type OIDCProvider struct {
	// Issuer is the issuer URL (server URL + "/default").
	Issuer       string
	ClientID     string
	ClientSecret string

	srv     *httptest.Server
	key     *rsa.PrivateKey
	foreign *rsa.PrivateKey

	mu    sync.Mutex
	codes map[string]pendingCode
}

type pendingCode struct {
	challenge, nonce, clientID, redirectURI string
	claims                                  IDClaims
}

// NewOIDCProvider starts a fake provider that lives for the test.
func NewOIDCProvider(t testing.TB) *OIDCProvider {
	t.Helper()
	p := &OIDCProvider{
		ClientID: "test-client", ClientSecret: "test-secret",
		key: mustKey(t), foreign: mustKey(t), codes: map[string]pendingCode{},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /default/.well-known/openid-configuration", p.discovery)
	mux.HandleFunc("GET /default/jwks", p.jwks)
	mux.HandleFunc("POST /default/token", p.token)
	p.srv = httptest.NewServer(mux)
	t.Cleanup(p.srv.Close)
	p.Issuer = p.srv.URL + "/default"
	return p
}

func mustKey(t testing.TB) *rsa.PrivateKey {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// Authorize plays the user consenting at the provider: it reads the
// authorization URL the API redirected to and returns the callback query the
// provider would send back to redirect_uri (state and code).
func (p *OIDCProvider) Authorize(t testing.TB, authURL string, c IDClaims) url.Values {
	t.Helper()
	u, err := url.Parse(authURL)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" {
		t.Fatalf("authorization request is not code + PKCE S256: %s", authURL)
	}
	for _, scope := range []string{"openid", "email", "profile"} {
		if !slices.Contains(strings.Fields(q.Get("scope")), scope) {
			t.Fatalf("scope %q missing: %s", scope, q.Get("scope"))
		}
	}
	code := rand.Text()
	p.mu.Lock()
	p.codes[code] = pendingCode{
		challenge: q.Get("code_challenge"), nonce: q.Get("nonce"),
		clientID: q.Get("client_id"), redirectURI: q.Get("redirect_uri"), claims: c,
	}
	p.mu.Unlock()
	return url.Values{"state": {q.Get("state")}, "code": {code}}
}

func (p *OIDCProvider) discovery(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, map[string]any{
		"issuer":                                p.Issuer,
		"authorization_endpoint":                p.Issuer + "/authorize",
		"token_endpoint":                        p.Issuer + "/token",
		"jwks_uri":                              p.Issuer + "/jwks",
		"response_types_supported":              []string{"code"},
		"subject_types_supported":               []string{"public"},
		"id_token_signing_alg_values_supported": []string{"RS256"},
		"code_challenge_methods_supported":      []string{"S256"},
	})
}

func (p *OIDCProvider) jwks(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, jose.JSONWebKeySet{Keys: []jose.JSONWebKey{
		{Key: &p.key.PublicKey, KeyID: "test", Algorithm: "RS256", Use: "sig"},
	}})
}

func (p *OIDCProvider) token(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	id, secret, ok := r.BasicAuth()
	if !ok {
		id, secret = r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
	}
	if id != p.ClientID || secret != p.ClientSecret {
		tokenError(w, "invalid_client")
		return
	}
	code := r.PostForm.Get("code")
	p.mu.Lock()
	pc, found := p.codes[code]
	delete(p.codes, code) // codes are single-use
	p.mu.Unlock()
	if !found || pc.redirectURI != r.PostForm.Get("redirect_uri") {
		tokenError(w, "invalid_grant")
		return
	}
	sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
	if base64.RawURLEncoding.EncodeToString(sum[:]) != pc.challenge {
		tokenError(w, "invalid_grant") // PKCE verifier does not match the challenge
		return
	}
	idToken, err := p.sign(pc)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{
		"access_token": rand.Text(), "token_type": "Bearer", "expires_in": 3600, "id_token": idToken,
	})
}

func (p *OIDCProvider) sign(pc pendingCode) (string, error) {
	c := pc.claims
	key := p.key
	if c.ForeignKey {
		key = p.foreign
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key},
		(&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", "test"))
	if err != nil {
		return "", err
	}
	aud, nonce, iss := pc.clientID, pc.nonce, p.Issuer
	if c.Audience != "" {
		aud = c.Audience
	}
	if c.Nonce != "" {
		nonce = c.Nonce
	}
	if c.WrongIssuer {
		iss = "https://impostor.example"
	}
	exp := c.ExpiresIn
	if exp == 0 {
		exp = time.Hour
	}
	now := time.Now()
	return jwt.Signed(signer).Claims(jwt.Claims{
		Issuer: iss, Subject: c.Subject, Audience: jwt.Audience{aud},
		IssuedAt: jwt.NewNumericDate(now.Add(-time.Minute)), Expiry: jwt.NewNumericDate(now.Add(exp)),
	}).Claims(map[string]any{
		"nonce": nonce, "email": c.Email, "email_verified": c.EmailVerified,
		"name": c.Name, "picture": c.Picture,
	}).Serialize()
}

func tokenError(w http.ResponseWriter, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
