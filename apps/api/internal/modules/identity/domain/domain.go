package domain

import (
	"context"
	"errors"
	"strings"
	"time"
)

// UserID identifies a portal user. Other modules store it as an opaque value.
type UserID string

// User is a person who signed in to the portal.
type User struct {
	ID        UserID
	Email     string
	Name      string
	AvatarURL string
	// CreatedAt is set once, on the first sign-in.
	CreatedAt time.Time
}

// Profile is what the identity provider asserts about the signed-in account.
type Profile struct {
	// Subject is the provider's stable account id ("sub"); users are matched on it.
	Subject       string
	Email         string
	EmailVerified bool
	Name          string
	AvatarURL     string
}

// Sign-in outcomes the HTTP adapter maps to /sign-in?error=<code>.
var (
	// ErrSignInFailed covers forged, replayed or expired state, a bad ID token
	// and provider errors other than a cancelled consent.
	ErrSignInFailed = errors.New("sign-in failed")
	// ErrSignInCancelled: the user declined at the provider.
	ErrSignInCancelled = errors.New("sign-in cancelled")
	// ErrEmailUnverified: the provider has not verified the account's email.
	ErrEmailUnverified = errors.New("email not verified")
	// ErrUnauthenticated: no valid session.
	ErrUnauthenticated = errors.New("unauthenticated")
)

// Validate accepts only profiles a user may be created or updated from.
func (p Profile) Validate() error {
	if p.Subject == "" || p.Email == "" {
		return ErrSignInFailed
	}
	if !p.EmailVerified {
		return ErrEmailUnverified
	}
	return nil
}

// SafeReturnPath returns raw if it is a path on this portal that a browser
// may be sent back to after sign-in, and "/" otherwise. It rejects absolute
// and scheme-relative URLs (open redirect), backslashes that browsers treat
// as slashes, control characters, and API paths.
func SafeReturnPath(raw string) string {
	if !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") ||
		strings.ContainsAny(raw, "\\") || strings.HasPrefix(raw, "/api/") || raw == "/api" {
		return "/"
	}
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			return "/"
		}
	}
	return raw
}

type userCtxKey struct{}

// WithUser returns ctx carrying the authenticated user's id.
func WithUser(ctx context.Context, id UserID) context.Context {
	return context.WithValue(ctx, userCtxKey{}, id)
}

// UserFrom returns the authenticated user's id carried by ctx.
func UserFrom(ctx context.Context) (UserID, bool) {
	id, ok := ctx.Value(userCtxKey{}).(UserID)
	return id, ok && id != ""
}
