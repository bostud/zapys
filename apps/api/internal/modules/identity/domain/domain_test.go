package domain_test

import (
	"errors"
	"testing"

	"github.com/bostud/zapys/apps/api/internal/modules/identity/domain"
)

func TestSafeReturnPath(t *testing.T) {
	cases := map[string]string{
		"":                          "/",
		"/":                         "/",
		"/calendar?view=week":       "/calendar?view=week",
		"/people/42#activity":       "/people/42#activity",
		"https://evil.example/":     "/",
		"//evil.example/path":       "/",
		`/\evil.example`:            "/",
		"calendar":                  "/",
		"javascript:alert(1)":       "/",
		"/ok\nSet-Cookie: x=1":      "/",
		"/%0d%0aLocation:%20/evil":  "/%0d%0aLocation:%20/evil", // stays encoded, still same-site
		"/api/auth/google/callback": "/",
	}
	for in, want := range cases {
		if got := domain.SafeReturnPath(in); got != want {
			t.Errorf("SafeReturnPath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestProfile_Validate(t *testing.T) {
	ok := domain.Profile{Subject: "g-1", Email: "olena@example.com", EmailVerified: true, Name: "Олена"}
	if err := ok.Validate(); err != nil {
		t.Fatalf("valid profile rejected: %v", err)
	}

	unverified := ok
	unverified.EmailVerified = false
	if err := unverified.Validate(); !errors.Is(err, domain.ErrEmailUnverified) {
		t.Fatalf("unverified email: got %v, want ErrEmailUnverified", err)
	}

	noSubject := ok
	noSubject.Subject = ""
	if err := noSubject.Validate(); !errors.Is(err, domain.ErrSignInFailed) {
		t.Fatalf("missing subject: got %v, want a sign-in failure", err)
	}
}
