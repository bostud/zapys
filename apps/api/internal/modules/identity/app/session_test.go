package app_test

import (
	"errors"
	"testing"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/identity/app"
	"github.com/bostud/zapys/apps/api/internal/modules/identity/domain"
)

func signedIn(t *testing.T, h *harness) string {
	t.Helper()
	res, err := h.auth.CompleteSignIn(ctx, app.Callback{State: start(t, h, "/"), Code: "good"})
	if err != nil {
		t.Fatal(err)
	}
	return res.SessionID
}

func TestAuthenticate_UnknownOrMissingSession(t *testing.T) {
	h := newHarness()
	for _, sid := range []string{"", "never-issued"} {
		if _, err := h.auth.Authenticate(ctx, sid); !errors.Is(err, domain.ErrUnauthenticated) {
			t.Errorf("Authenticate(%q) err = %v, want ErrUnauthenticated", sid, err)
		}
		if _, err := h.auth.CurrentUser(ctx, sid); !errors.Is(err, domain.ErrUnauthenticated) {
			t.Errorf("CurrentUser(%q) err = %v, want ErrUnauthenticated", sid, err)
		}
	}
}

func TestAuthenticate_ExtendsSession(t *testing.T) {
	h := newHarness()
	sid := signedIn(t, h)
	h.sessions.lastTTL = 0

	id, err := h.auth.Authenticate(ctx, sid)
	if err != nil || id == "" {
		t.Fatalf("Authenticate = %q, %v", id, err)
	}
	if h.sessions.lastTTL != 720*time.Hour {
		t.Fatalf("session not extended to the full TTL: %v", h.sessions.lastTTL)
	}
}

func TestSignOut_RevokesSession(t *testing.T) {
	h := newHarness()
	sid := signedIn(t, h)

	if err := h.auth.SignOut(ctx, sid); err != nil {
		t.Fatal(err)
	}
	if _, err := h.auth.CurrentUser(ctx, sid); !errors.Is(err, domain.ErrUnauthenticated) {
		t.Fatalf("old session still accepted: %v", err)
	}
	if err := h.auth.SignOut(ctx, sid); err != nil {
		t.Fatalf("signing out twice must be harmless: %v", err)
	}
	if err := h.auth.SignOut(ctx, ""); err != nil {
		t.Fatalf("signing out without a session must be harmless: %v", err)
	}
}

func TestCurrentUser_SessionOfDeletedUserIsSignedOut(t *testing.T) {
	h := newHarness()
	sid := signedIn(t, h)
	h.users.bySubject = map[string]domain.User{}

	if _, err := h.auth.CurrentUser(ctx, sid); !errors.Is(err, domain.ErrUnauthenticated) {
		t.Fatalf("err = %v, want ErrUnauthenticated", err)
	}
	if _, ok := h.sessions.m[sid]; ok {
		t.Fatal("orphaned session must be deleted")
	}
}
