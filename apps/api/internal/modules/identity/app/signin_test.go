package app_test

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/identity/app"
	"github.com/bostud/zapys/apps/api/internal/modules/identity/domain"
)

var ctx = context.Background()

// start begins a sign-in and returns the state the provider would echo back.
func start(t *testing.T, h *harness, returnTo string) string {
	t.Helper()
	redirect, err := h.auth.StartSignIn(ctx, returnTo)
	if err != nil {
		t.Fatalf("StartSignIn: %v", err)
	}
	u, err := url.Parse(redirect)
	if err != nil || !strings.HasPrefix(redirect, "https://idp.example/authorize?") {
		t.Fatalf("redirect = %q", redirect)
	}
	return u.Query().Get("state")
}

func TestStartSignIn_BindsFreshStateNonceAndVerifier(t *testing.T) {
	h := newHarness()
	s1 := start(t, h, "/calendar")
	first := h.provider.lastAuth
	s2 := start(t, h, "/calendar")
	second := h.provider.lastAuth

	for _, k := range []string{"state", "nonce", "verifier"} {
		if len(first.Get(k)) < 43 { // 32 random bytes, base64url
			t.Errorf("%s too short: %q", k, first.Get(k))
		}
		if first.Get(k) == second.Get(k) {
			t.Errorf("%s reused across sign-ins", k)
		}
	}
	if s1 == s2 {
		t.Fatal("state reused")
	}
	if h.states.lastTTL != 10*time.Minute {
		t.Fatalf("pending sign-in TTL = %v, want 10m", h.states.lastTTL)
	}
	saved := h.states.m[s1]
	if saved.Nonce != first.Get("nonce") || saved.Verifier != first.Get("verifier") {
		t.Fatalf("state not bound to nonce/verifier: %+v", saved)
	}
}

func TestStartSignIn_SanitizesReturnTo(t *testing.T) {
	h := newHarness()
	state := start(t, h, "https://evil.example/")
	if got := h.states.m[state].ReturnTo; got != "/" {
		t.Fatalf("ReturnTo = %q, want /", got)
	}
}

func TestCompleteSignIn_FirstSignInCreatesUserAndSession(t *testing.T) {
	h := newHarness()
	state := start(t, h, "/calendar?view=week")

	res, err := h.auth.CompleteSignIn(ctx, app.Callback{State: state, Code: "good"})
	if err != nil {
		t.Fatalf("CompleteSignIn: %v", err)
	}
	if res.ReturnTo != "/calendar?view=week" {
		t.Fatalf("ReturnTo = %q", res.ReturnTo)
	}
	if h.provider.exchange.verifier != h.provider.lastAuth.Get("verifier") ||
		h.provider.exchange.nonce != h.provider.lastAuth.Get("nonce") {
		t.Fatal("exchange did not use the verifier and nonce of this sign-in")
	}
	if h.sessions.lastTTL != 720*time.Hour {
		t.Fatalf("session TTL = %v", h.sessions.lastTTL)
	}
	u, err := h.auth.CurrentUser(ctx, res.SessionID)
	if err != nil || u.Email != "olena@example.com" || u.Name != "Олена Коваль" {
		t.Fatalf("CurrentUser = %+v, %v", u, err)
	}
}

func TestCompleteSignIn_RepeatSignInKeepsUserAndRefreshesProfile(t *testing.T) {
	h := newHarness()
	first, err := h.auth.CompleteSignIn(ctx, app.Callback{State: start(t, h, "/"), Code: "good"})
	if err != nil {
		t.Fatal(err)
	}
	u1, _ := h.auth.CurrentUser(ctx, first.SessionID)

	h.provider.profile.Name = "Олена Бойко"
	second, err := h.auth.CompleteSignIn(ctx, app.Callback{State: start(t, h, "/"), Code: "good"})
	if err != nil {
		t.Fatal(err)
	}
	u2, _ := h.auth.CurrentUser(ctx, second.SessionID)

	if u1.ID != u2.ID {
		t.Fatalf("repeat sign-in created a new user: %s != %s", u1.ID, u2.ID)
	}
	if u2.Name != "Олена Бойко" {
		t.Fatalf("name not refreshed: %q", u2.Name)
	}
}

func TestCompleteSignIn_UnverifiedEmailCreatesNothing(t *testing.T) {
	h := newHarness()
	h.provider.profile.EmailVerified = false

	_, err := h.auth.CompleteSignIn(ctx, app.Callback{State: start(t, h, "/"), Code: "good"})
	if !errors.Is(err, domain.ErrEmailUnverified) {
		t.Fatalf("err = %v, want ErrEmailUnverified", err)
	}
	if len(h.users.bySubject) != 0 || len(h.sessions.m) != 0 {
		t.Fatal("unverified sign-in must not create a user or a session")
	}
}

func TestCompleteSignIn_RejectsBadState(t *testing.T) {
	cases := map[string]func(t *testing.T, h *harness) app.Callback{
		"missing state": func(*testing.T, *harness) app.Callback { return app.Callback{Code: "good"} },
		"forged state": func(t *testing.T, h *harness) app.Callback {
			start(t, h, "/")
			return app.Callback{State: "not-issued-by-us", Code: "good"}
		},
		"expired state": func(t *testing.T, h *harness) app.Callback {
			s := start(t, h, "/")
			delete(h.states.m, s) // what the 10-minute TTL does in Redis
			return app.Callback{State: s, Code: "good"}
		},
	}
	for name, cb := range cases {
		t.Run(name, func(t *testing.T) {
			h := newHarness()
			_, err := h.auth.CompleteSignIn(ctx, cb(t, h))
			if !errors.Is(err, domain.ErrSignInFailed) {
				t.Fatalf("err = %v, want ErrSignInFailed", err)
			}
			if len(h.sessions.m) != 0 {
				t.Fatal("session created")
			}
		})
	}
}

func TestCompleteSignIn_StateIsSingleUse(t *testing.T) {
	h := newHarness()
	cb := app.Callback{State: start(t, h, "/"), Code: "good"}
	if _, err := h.auth.CompleteSignIn(ctx, cb); err != nil {
		t.Fatal(err)
	}
	if _, err := h.auth.CompleteSignIn(ctx, cb); !errors.Is(err, domain.ErrSignInFailed) {
		t.Fatalf("replayed callback: err = %v, want ErrSignInFailed", err)
	}
	if len(h.sessions.m) != 1 {
		t.Fatalf("sessions = %d, want 1", len(h.sessions.m))
	}
}

func TestCompleteSignIn_ProviderErrors(t *testing.T) {
	h := newHarness()
	_, err := h.auth.CompleteSignIn(ctx, app.Callback{State: start(t, h, "/"), Error: "access_denied"})
	if !errors.Is(err, domain.ErrSignInCancelled) {
		t.Fatalf("access_denied: err = %v, want ErrSignInCancelled", err)
	}

	_, err = h.auth.CompleteSignIn(ctx, app.Callback{State: start(t, h, "/"), Error: "server_error"})
	if !errors.Is(err, domain.ErrSignInFailed) {
		t.Fatalf("server_error: err = %v, want ErrSignInFailed", err)
	}

	_, err = h.auth.CompleteSignIn(ctx, app.Callback{State: start(t, h, "/"), Code: "stolen"})
	if !errors.Is(err, domain.ErrSignInFailed) {
		t.Fatalf("rejected code: err = %v, want ErrSignInFailed", err)
	}

	h.provider.exchErr = errors.New("id token: nonce mismatch")
	_, err = h.auth.CompleteSignIn(ctx, app.Callback{State: start(t, h, "/"), Code: "good"})
	if !errors.Is(err, domain.ErrSignInFailed) {
		t.Fatalf("bad id token: err = %v, want ErrSignInFailed", err)
	}
	if len(h.sessions.m) != 0 {
		t.Fatal("failed sign-ins must not create sessions")
	}
}
