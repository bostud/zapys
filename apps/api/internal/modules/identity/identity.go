// Package identity is the public facade of the identity module: the only
// package other modules and bootstrap may import (ADR-0003). It signs users in
// with an OpenID Connect provider and tells other modules who the current
// user is.
package identity

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"

	identityhttp "github.com/bostud/zapys/apps/api/internal/modules/identity/adapters/http"
	"github.com/bostud/zapys/apps/api/internal/modules/identity/adapters/oidc"
	identitypg "github.com/bostud/zapys/apps/api/internal/modules/identity/adapters/postgres"
	identityredis "github.com/bostud/zapys/apps/api/internal/modules/identity/adapters/redis"
	"github.com/bostud/zapys/apps/api/internal/modules/identity/app"
	"github.com/bostud/zapys/apps/api/internal/modules/identity/domain"
)

// UserID identifies a portal user; other modules store it as an opaque value.
type UserID = domain.UserID

// UserFrom returns the signed-in user of a request that passed RequireUser.
func UserFrom(ctx context.Context) (UserID, bool) { return domain.UserFrom(ctx) }

// WithUser returns ctx carrying a signed-in user, as RequireUser does. Other
// modules use it to test their handlers without a session.
func WithUser(ctx context.Context, id UserID) context.Context { return domain.WithUser(ctx, id) }

// OIDC is the OAuth client registered at the identity provider.
type OIDC struct {
	IssuerURL      string
	BackchannelURL string
	ClientID       string
	ClientSecret   string
}

// Deps are the infrastructure handles and settings the module needs.
type Deps struct {
	Postgres *pgxpool.Pool
	Redis    *goredis.Client
	OIDC     OIDC
	// PublicURL is the portal origin; the OAuth redirect URI is built from it.
	PublicURL     string
	SessionTTL    time.Duration
	SecureCookies bool
	Log           *slog.Logger
}

// Module is the wired identity module.
type Module struct {
	auth *app.Auth
	opts identityhttp.Options
}

// The sign-in endpoints that browsers open as pages.
const (
	// StartPath sends the browser to the provider.
	StartPath = "/api/auth/google/start"
	// RedirectPath is where the provider sends the browser back to.
	RedirectPath = "/api/auth/google/callback"
)

// New wires the module's adapters into its use cases. It does not contact the
// provider; discovery happens on the first sign-in.
func New(d Deps) *Module {
	provider := oidc.New(oidc.Config{
		IssuerURL: d.OIDC.IssuerURL, BackchannelURL: d.OIDC.BackchannelURL,
		ClientID: d.OIDC.ClientID, ClientSecret: d.OIDC.ClientSecret,
		RedirectURL: d.PublicURL + RedirectPath,
	})
	return &Module{
		auth: app.NewAuth(provider, identitypg.NewUsers(d.Postgres),
			identityredis.NewSessions(d.Redis), identityredis.NewLoginStates(d.Redis), d.SessionTTL),
		opts: identityhttp.Options{SecureCookies: d.SecureCookies, Log: d.Log},
	}
}

// RegisterHTTP mounts the public sign-in endpoints and GET /api/me.
func (m *Module) RegisterHTTP(mux *http.ServeMux) { identityhttp.Register(mux, m.auth, m.opts) }

// RequireUser answers 401 unless the request has a valid session; behind it,
// UserFrom returns the signed-in user.
func (m *Module) RequireUser(next http.Handler) http.Handler {
	return identityhttp.RequireUser(m.auth, m.opts.Log, next)
}

// CountUsers returns how many users have ever signed in (portal-stats spec).
func (m *Module) CountUsers(ctx context.Context) (int64, error) { return m.auth.CountUsers(ctx) }
