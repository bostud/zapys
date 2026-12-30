package app

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/identity/domain"
)

// loginStateTTL bounds how long a started sign-in can be completed
// (user-auth spec: state older than 10 minutes is rejected).
const loginStateTTL = 10 * time.Minute

// LoginState is what a started sign-in remembers until its callback.
type LoginState struct {
	Verifier string // PKCE code_verifier
	Nonce    string // expected ID token nonce
	ReturnTo string // already sanitized
}

// LoginStates stores pending sign-ins. Take must be atomic and single-use:
// it returns ok=false for unknown, expired or already taken states.
type LoginStates interface {
	Save(ctx context.Context, state string, s LoginState, ttl time.Duration) error
	Take(ctx context.Context, state string) (s LoginState, ok bool, err error)
}

// Sessions stores server-side sessions keyed by an unguessable id.
type Sessions interface {
	Create(ctx context.Context, user domain.UserID, ttl time.Duration) (sessionID string, err error)
	// Touch returns the session's user and extends its lifetime to ttl.
	Touch(ctx context.Context, sessionID string, ttl time.Duration) (user domain.UserID, ok bool, err error)
	Delete(ctx context.Context, sessionID string) error
}

// Users stores portal users matched on the provider's subject.
type Users interface {
	// Upsert creates the user on first sign-in and refreshes email, name and
	// avatar on later ones.
	Upsert(ctx context.Context, p domain.Profile) (domain.User, error)
	Get(ctx context.Context, id domain.UserID) (u domain.User, ok bool, err error)
	// Count returns how many users there are.
	Count(ctx context.Context) (int64, error)
}

// Provider is the OpenID Connect identity provider (Google).
type Provider interface {
	AuthCodeURL(ctx context.Context, state, nonce, verifier string) (string, error)
	// Exchange redeems code with the PKCE verifier and returns the verified
	// ID token claims; it fails if the token's nonce differs from nonce.
	Exchange(ctx context.Context, code, verifier, nonce string) (domain.Profile, error)
}

// Callback is what the provider sends back to the redirect URI.
type Callback struct {
	State string
	Code  string
	Error string // OAuth error code, e.g. access_denied
}

// SignInResult is a completed sign-in.
type SignInResult struct {
	SessionID string
	ReturnTo  string
}

// Auth implements sign-in, session lookup and sign-out.
type Auth struct {
	provider   Provider
	users      Users
	sessions   Sessions
	states     LoginStates
	sessionTTL time.Duration
}

func NewAuth(p Provider, u Users, s Sessions, ls LoginStates, sessionTTL time.Duration) *Auth {
	return &Auth{provider: p, users: u, sessions: s, states: ls, sessionTTL: sessionTTL}
}

// StartSignIn records a pending sign-in and returns the provider URL to send
// the browser to.
func (a *Auth) StartSignIn(ctx context.Context, returnTo string) (string, error) {
	state, nonce, verifier := randomToken(), randomToken(), randomToken()
	err := a.states.Save(ctx, state, LoginState{
		Verifier: verifier, Nonce: nonce, ReturnTo: domain.SafeReturnPath(returnTo),
	}, loginStateTTL)
	if err != nil {
		return "", fmt.Errorf("save login state: %w", err)
	}
	return a.provider.AuthCodeURL(ctx, state, nonce, verifier)
}

// CompleteSignIn validates the callback, creates or refreshes the user and
// opens a session. Errors wrap domain.ErrSignInFailed, ErrSignInCancelled or
// ErrEmailUnverified; any other error is an infrastructure failure.
func (a *Auth) CompleteSignIn(ctx context.Context, cb Callback) (SignInResult, error) {
	if cb.State == "" {
		return SignInResult{}, fmt.Errorf("%w: callback without state", domain.ErrSignInFailed)
	}
	ls, ok, err := a.states.Take(ctx, cb.State)
	if err != nil {
		return SignInResult{}, fmt.Errorf("take login state: %w", err)
	}
	if !ok {
		return SignInResult{}, fmt.Errorf("%w: unknown, expired or reused state", domain.ErrSignInFailed)
	}
	switch {
	case cb.Error == "access_denied":
		return SignInResult{}, domain.ErrSignInCancelled
	case cb.Error != "":
		return SignInResult{}, fmt.Errorf("%w: provider error %q", domain.ErrSignInFailed, cb.Error)
	case cb.Code == "":
		return SignInResult{}, fmt.Errorf("%w: callback without code", domain.ErrSignInFailed)
	}

	profile, err := a.provider.Exchange(ctx, cb.Code, ls.Verifier, ls.Nonce)
	if err != nil {
		return SignInResult{}, fmt.Errorf("%w: %w", domain.ErrSignInFailed, err)
	}
	if err := profile.Validate(); err != nil {
		return SignInResult{}, err
	}
	user, err := a.users.Upsert(ctx, profile)
	if err != nil {
		return SignInResult{}, fmt.Errorf("upsert user: %w", err)
	}
	sid, err := a.sessions.Create(ctx, user.ID, a.sessionTTL)
	if err != nil {
		return SignInResult{}, fmt.Errorf("create session: %w", err)
	}
	return SignInResult{SessionID: sid, ReturnTo: ls.ReturnTo}, nil
}

// CountUsers returns how many users have ever signed in.
func (a *Auth) CountUsers(ctx context.Context) (int64, error) { return a.users.Count(ctx) }

// Authenticate returns the user of a session and extends it. It does not
// touch the database, so it is cheap enough for every request.
func (a *Auth) Authenticate(ctx context.Context, sessionID string) (domain.UserID, error) {
	if sessionID == "" {
		return "", domain.ErrUnauthenticated
	}
	id, ok, err := a.sessions.Touch(ctx, sessionID, a.sessionTTL)
	if err != nil {
		return "", fmt.Errorf("touch session: %w", err)
	}
	if !ok {
		return "", domain.ErrUnauthenticated
	}
	return id, nil
}

// CurrentUser returns the user of a valid session.
func (a *Auth) CurrentUser(ctx context.Context, sessionID string) (domain.User, error) {
	id, err := a.Authenticate(ctx, sessionID)
	if err != nil {
		return domain.User{}, err
	}
	u, ok, err := a.users.Get(ctx, id)
	if err != nil {
		return domain.User{}, fmt.Errorf("get user: %w", err)
	}
	if !ok {
		// The session outlived its user; treat it as signed out.
		return domain.User{}, errors.Join(domain.ErrUnauthenticated, a.sessions.Delete(ctx, sessionID))
	}
	return u, nil
}

// SignOut revokes the session. Revoking an unknown session is not an error.
func (a *Auth) SignOut(ctx context.Context, sessionID string) error {
	if sessionID == "" {
		return nil
	}
	return a.sessions.Delete(ctx, sessionID)
}

// randomToken returns 32 random bytes, base64url without padding (43 chars).
func randomToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // never fails (crypto/rand, Go ≥ 1.24)
	return base64.RawURLEncoding.EncodeToString(b)
}
