package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	identityhttp "github.com/bostud/zapys/apps/api/internal/modules/identity/adapters/http"
	"github.com/bostud/zapys/apps/api/internal/modules/identity/adapters/oidc"
	"github.com/bostud/zapys/apps/api/internal/modules/identity/app"
	"github.com/bostud/zapys/apps/api/internal/modules/identity/domain"
	"github.com/bostud/zapys/apps/api/internal/testinfra"
)

// --- in-memory stores -------------------------------------------------------

type memStates struct {
	mu sync.Mutex
	m  map[string]app.LoginState
}

func (s *memStates) Save(_ context.Context, k string, v app.LoginState, _ time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[k] = v
	return nil
}

func (s *memStates) Take(_ context.Context, k string) (app.LoginState, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.m[k]
	delete(s.m, k)
	return v, ok, nil
}

type memSessions struct {
	mu sync.Mutex
	m  map[string]domain.UserID
	n  int
}

func (s *memSessions) Create(_ context.Context, id domain.UserID, _ time.Duration) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.n++
	sid := fmt.Sprintf("session-%d-%s", s.n, strings.Repeat("x", 40))
	s.m[sid] = id
	return sid, nil
}

func (s *memSessions) Touch(_ context.Context, sid string, _ time.Duration) (domain.UserID, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id, ok := s.m[sid]
	return id, ok, nil
}

func (s *memSessions) Delete(_ context.Context, sid string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.m, sid)
	return nil
}

type memUsers struct {
	mu sync.Mutex
	m  map[string]domain.User
}

func (u *memUsers) Upsert(_ context.Context, p domain.Profile) (domain.User, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	user, ok := u.m[p.Subject]
	if !ok {
		user.ID = domain.UserID("user-" + p.Subject)
	}
	user.Email, user.Name, user.AvatarURL = p.Email, p.Name, p.AvatarURL
	u.m[p.Subject] = user
	return user, nil
}

func (*memUsers) Count(context.Context) (int64, error) { return 0, nil }

func (u *memUsers) Get(_ context.Context, id domain.UserID) (domain.User, bool, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	for _, user := range u.m {
		if user.ID == id {
			return user, true, nil
		}
	}
	return domain.User{}, false, nil
}

// --- harness ------------------------------------------------------------------

type env struct {
	idp     *testinfra.OIDCProvider
	handler http.Handler
	logs    *bytes.Buffer
}

func newEnv(t *testing.T, secure bool) *env {
	t.Helper()
	idp := testinfra.NewOIDCProvider(t)
	provider := oidc.New(oidc.Config{
		IssuerURL: idp.Issuer, ClientID: idp.ClientID, ClientSecret: idp.ClientSecret,
		RedirectURL: "http://localhost:5173/api/auth/google/callback",
	})
	auth := app.NewAuth(provider, &memUsers{m: map[string]domain.User{}},
		&memSessions{m: map[string]domain.UserID{}}, &memStates{m: map[string]app.LoginState{}}, 720*time.Hour)

	logs := &bytes.Buffer{}
	mux := http.NewServeMux()
	identityhttp.Register(mux, auth, identityhttp.Options{
		SecureCookies: secure, Log: slog.New(slog.NewJSONHandler(logs, nil)),
	})
	protected := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, _ := domain.UserFrom(r.Context())
		_, _ = io.WriteString(w, string(id))
	})
	mux.Handle("GET /api/protected", identityhttp.RequireUser(auth, slog.New(slog.NewJSONHandler(logs, nil)), protected))
	return &env{idp: idp, handler: mux, logs: logs}
}

// response is a fully read HTTP response.
type response struct {
	StatusCode int
	Header     http.Header
	Body       string
	Cookies    []*http.Cookie
}

func (e *env) do(t *testing.T, method, target string, cookies ...*http.Cookie) response {
	t.Helper()
	req := httptest.NewRequest(method, target, nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	res := rec.Result()
	body, _ := io.ReadAll(res.Body)
	return response{StatusCode: res.StatusCode, Header: res.Header, Body: string(body), Cookies: res.Cookies()}
}

func olena() testinfra.IDClaims {
	return testinfra.IDClaims{Subject: "g-1", Email: "olena@example.com", EmailVerified: true, Name: "Олена", Picture: "https://lh3.example/o.png"}
}

// begin calls start and returns the provider authorization URL.
func (e *env) begin(t *testing.T, returnTo string) string {
	t.Helper()
	res := e.do(t, http.MethodGet, "/api/auth/google/start?returnTo="+url.QueryEscape(returnTo))
	if res.StatusCode != http.StatusFound {
		t.Fatalf("start status = %d", res.StatusCode)
	}
	return res.Header.Get("Location")
}

// signIn runs the full flow and returns the callback response.
func (e *env) signIn(t *testing.T, returnTo string, c testinfra.IDClaims) response {
	t.Helper()
	cb := e.idp.Authorize(t, e.begin(t, returnTo), c)
	return e.do(t, http.MethodGet, "/api/auth/google/callback?"+cb.Encode())
}

func sessionCookie(t *testing.T, res response) *http.Cookie {
	t.Helper()
	for _, c := range res.Cookies {
		if c.Name == "zapys_session" {
			return c
		}
	}
	t.Fatalf("no zapys_session cookie in %v", res.Header.Values("Set-Cookie"))
	return nil
}

func assertSignInError(t *testing.T, res response, code string) {
	t.Helper()
	if res.StatusCode != http.StatusFound || res.Header.Get("Location") != "/sign-in?error="+code {
		t.Fatalf("got %d Location=%q, want 302 /sign-in?error=%s", res.StatusCode, res.Header.Get("Location"), code)
	}
	for _, c := range res.Cookies {
		if c.Name == "zapys_session" && c.MaxAge >= 0 {
			t.Fatal("failed sign-in must not set a session cookie")
		}
	}
}

// --- tests --------------------------------------------------------------------

func TestStart_RedirectsToProviderWithPKCE(t *testing.T) {
	e := newEnv(t, false)
	loc, err := url.Parse(e.begin(t, "/calendar"))
	if err != nil {
		t.Fatal(err)
	}
	q := loc.Query()
	if !strings.HasPrefix(loc.String(), e.idp.Issuer+"/authorize") ||
		q.Get("state") == "" || q.Get("nonce") == "" || q.Get("code_challenge") == "" || q.Get("code_challenge_method") != "S256" {
		t.Fatalf("Location = %s", loc)
	}
}

func TestCallback_SuccessSetsCookieAndReturns(t *testing.T) {
	for _, secure := range []bool{false, true} {
		t.Run(fmt.Sprintf("secure=%v", secure), func(t *testing.T) {
			e := newEnv(t, secure)
			res := e.signIn(t, "/calendar?view=week", olena())

			if res.StatusCode != http.StatusFound || res.Header.Get("Location") != "/calendar?view=week" {
				t.Fatalf("got %d Location=%q", res.StatusCode, res.Header.Get("Location"))
			}
			c := sessionCookie(t, res)
			if !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Path != "/" || c.Secure != secure || c.MaxAge <= 0 {
				t.Fatalf("cookie attributes = %+v", c)
			}
			if res.Header.Get("Cache-Control") != "no-store" || res.Header.Get("Referrer-Policy") != "no-referrer" {
				t.Fatalf("callback must not be cached or leak the code via Referer: %v", res.Header)
			}
		})
	}
}

func TestCallback_OpenRedirectIsNeutralized(t *testing.T) {
	e := newEnv(t, false)
	res := e.signIn(t, "https://evil.example/", olena())
	if loc := res.Header.Get("Location"); loc != "/" {
		t.Fatalf("Location = %q, want /", loc)
	}
}

func TestCallback_Failures(t *testing.T) {
	t.Run("forged state", func(t *testing.T) {
		e := newEnv(t, false)
		e.begin(t, "/")
		assertSignInError(t, e.do(t, http.MethodGet, "/api/auth/google/callback?state=forged&code=x"), "failed")
	})
	t.Run("replayed callback", func(t *testing.T) {
		e := newEnv(t, false)
		cb := e.idp.Authorize(t, e.begin(t, "/"), olena())
		if res := e.do(t, http.MethodGet, "/api/auth/google/callback?"+cb.Encode()); res.StatusCode != http.StatusFound {
			t.Fatal(res.StatusCode)
		}
		assertSignInError(t, e.do(t, http.MethodGet, "/api/auth/google/callback?"+cb.Encode()), "failed")
	})
	t.Run("user cancelled", func(t *testing.T) {
		e := newEnv(t, false)
		state := e.idp.Authorize(t, e.begin(t, "/"), olena()).Get("state")
		assertSignInError(t, e.do(t, http.MethodGet, "/api/auth/google/callback?error=access_denied&state="+state), "cancelled")
	})
	t.Run("email not verified", func(t *testing.T) {
		e := newEnv(t, false)
		c := olena()
		c.EmailVerified = false
		assertSignInError(t, e.signIn(t, "/", c), "email_unverified")
	})
	t.Run("bad id token", func(t *testing.T) {
		e := newEnv(t, false)
		c := olena()
		c.ForeignKey = true
		assertSignInError(t, e.signIn(t, "/", c), "failed")
	})
}

func TestMe(t *testing.T) {
	e := newEnv(t, false)

	res := e.do(t, http.MethodGet, "/api/me")
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("anonymous /api/me = %d", res.StatusCode)
	}
	var errBody struct{ Error struct{ Code string } }
	_ = json.Unmarshal([]byte(res.Body), &errBody)
	if errBody.Error.Code != "unauthenticated" {
		t.Fatalf("error code = %q", errBody.Error.Code)
	}

	cookie := sessionCookie(t, e.signIn(t, "/", olena()))
	res = e.do(t, http.MethodGet, "/api/me", cookie)
	var me map[string]string
	if err := json.Unmarshal([]byte(res.Body), &me); err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("/api/me = %d, %v", res.StatusCode, err)
	}
	want := map[string]string{"id": "user-g-1", "name": "Олена", "email": "olena@example.com", "avatarUrl": "https://lh3.example/o.png"}
	for k, v := range want {
		if me[k] != v {
			t.Errorf("me[%q] = %q, want %q", k, me[k], v)
		}
	}
	if res.Header.Get("Cache-Control") != "no-store" {
		t.Error("/api/me must not be cached")
	}
}

func TestLogout_RevokesAndClearsCookie(t *testing.T) {
	e := newEnv(t, false)
	cookie := sessionCookie(t, e.signIn(t, "/", olena()))

	res := e.do(t, http.MethodPost, "/api/auth/logout", cookie)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("logout = %d", res.StatusCode)
	}
	if cleared := sessionCookie(t, res); cleared.MaxAge >= 0 || cleared.Value != "" {
		t.Fatalf("cookie not cleared: %+v", cleared)
	}
	if res := e.do(t, http.MethodGet, "/api/me", cookie); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old cookie after logout: /api/me = %d", res.StatusCode)
	}
	if res := e.do(t, http.MethodPost, "/api/auth/logout"); res.StatusCode != http.StatusNoContent {
		t.Fatalf("logout without session = %d", res.StatusCode)
	}
}

func TestRequireUser(t *testing.T) {
	e := newEnv(t, false)
	if res := e.do(t, http.MethodGet, "/api/protected"); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("anonymous = %d", res.StatusCode)
	}
	bogus := &http.Cookie{Name: "zapys_session", Value: "made-up"}
	if res := e.do(t, http.MethodGet, "/api/protected", bogus); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("bogus cookie = %d", res.StatusCode)
	}
	cookie := sessionCookie(t, e.signIn(t, "/", olena()))
	res := e.do(t, http.MethodGet, "/api/protected", cookie)
	if res.StatusCode != http.StatusOK || res.Body != "user-g-1" {
		t.Fatalf("signed in = %d %q", res.StatusCode, res.Body)
	}
}
