package app_test

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/identity/app"
	"github.com/bostud/zapys/apps/api/internal/modules/identity/domain"
)

type fakeStates struct {
	m       map[string]app.LoginState
	lastTTL time.Duration
}

func (f *fakeStates) Save(_ context.Context, state string, s app.LoginState, ttl time.Duration) error {
	f.m[state], f.lastTTL = s, ttl
	return nil
}

func (f *fakeStates) Take(_ context.Context, state string) (app.LoginState, bool, error) {
	s, ok := f.m[state]
	delete(f.m, state)
	return s, ok, nil
}

type fakeSessions struct {
	m       map[string]domain.UserID
	lastTTL time.Duration
	n       int
}

func (f *fakeSessions) Create(_ context.Context, id domain.UserID, ttl time.Duration) (string, error) {
	f.n++
	sid := fmt.Sprintf("sid-%d", f.n)
	f.m[sid], f.lastTTL = id, ttl
	return sid, nil
}

func (f *fakeSessions) Touch(_ context.Context, sid string, ttl time.Duration) (domain.UserID, bool, error) {
	id, ok := f.m[sid]
	if ok {
		f.lastTTL = ttl
	}
	return id, ok, nil
}

func (f *fakeSessions) Delete(_ context.Context, sid string) error {
	delete(f.m, sid)
	return nil
}

type fakeUsers struct {
	bySubject map[string]domain.User
	n         int
}

func (f *fakeUsers) Upsert(_ context.Context, p domain.Profile) (domain.User, error) {
	u, ok := f.bySubject[p.Subject]
	if !ok {
		f.n++
		u = domain.User{ID: domain.UserID(fmt.Sprintf("user-%d", f.n)), CreatedAt: time.Now()}
	}
	u.Email, u.Name, u.AvatarURL = p.Email, p.Name, p.AvatarURL
	f.bySubject[p.Subject] = u
	return u, nil
}

func (f *fakeUsers) Get(_ context.Context, id domain.UserID) (domain.User, bool, error) {
	for _, u := range f.bySubject {
		if u.ID == id {
			return u, true, nil
		}
	}
	return domain.User{}, false, nil
}

func (f *fakeUsers) Count(context.Context) (int64, error) { return int64(len(f.bySubject)), nil }

// fakeProvider issues codes for profiles and checks that the code exchange
// sees the verifier and nonce bound to the authorization request.
type fakeProvider struct {
	profile  domain.Profile // returned for code "good"
	exchErr  error
	lastAuth url.Values
	exchange struct{ code, verifier, nonce string }
}

func (f *fakeProvider) AuthCodeURL(_ context.Context, state, nonce, verifier string) (string, error) {
	f.lastAuth = url.Values{"state": {state}, "nonce": {nonce}, "verifier": {verifier}}
	return "https://idp.example/authorize?" + f.lastAuth.Encode(), nil
}

func (f *fakeProvider) Exchange(_ context.Context, code, verifier, nonce string) (domain.Profile, error) {
	f.exchange.code, f.exchange.verifier, f.exchange.nonce = code, verifier, nonce
	if f.exchErr != nil {
		return domain.Profile{}, f.exchErr
	}
	if code != "good" {
		return domain.Profile{}, errors.New("invalid_grant")
	}
	return f.profile, nil
}

type harness struct {
	auth     *app.Auth
	states   *fakeStates
	sessions *fakeSessions
	users    *fakeUsers
	provider *fakeProvider
}

func newHarness() *harness {
	h := &harness{
		states:   &fakeStates{m: map[string]app.LoginState{}},
		sessions: &fakeSessions{m: map[string]domain.UserID{}},
		users:    &fakeUsers{bySubject: map[string]domain.User{}},
		provider: &fakeProvider{profile: domain.Profile{
			Subject: "google-123", Email: "olena@example.com", EmailVerified: true,
			Name: "Олена Коваль", AvatarURL: "https://lh3.example/a.png",
		}},
	}
	h.auth = app.NewAuth(h.provider, h.users, h.sessions, h.states, 720*time.Hour)
	return h
}
