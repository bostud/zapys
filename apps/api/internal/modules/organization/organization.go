// Package organization is the public facade of the organization module
// (ADR-0003): the user's single organization, which owns all workspace data
// and fixes the currency and time zone it is counted in.
package organization

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bostud/zapys/apps/api/internal/modules/identity"
	orghttp "github.com/bostud/zapys/apps/api/internal/modules/organization/adapters/http"
	orgpg "github.com/bostud/zapys/apps/api/internal/modules/organization/adapters/postgres"
	"github.com/bostud/zapys/apps/api/internal/modules/organization/app"
	"github.com/bostud/zapys/apps/api/internal/modules/organization/domain"
	"github.com/bostud/zapys/apps/api/internal/platform/httpjson"
)

// ErrNotFound: the user has not created an organization yet.
var ErrNotFound = domain.ErrNotFound

// Organization is what other modules need to know about an organization.
type Organization struct {
	ID       string
	Currency string
	// Location is the organization's time zone, ready for period math.
	Location *time.Location
}

// Deps are the infrastructure handles the module needs.
type Deps struct {
	Postgres *pgxpool.Pool
	Log      *slog.Logger
}

// Module is the wired organization module.
type Module struct {
	svc *app.Service
	log *slog.Logger
}

func New(d Deps) *Module {
	return &Module{svc: app.NewService(orgpg.NewOrganizations(d.Postgres)), log: d.Log}
}

// RegisterHTTP mounts /api/organization; mount it behind identity.RequireUser.
func (m *Module) RegisterHTTP(mux *http.ServeMux) { orghttp.Register(mux, m.svc, m.log) }

// ForUser returns the user's organization or ErrNotFound.
func (m *Module) ForUser(ctx context.Context, user identity.UserID) (Organization, error) {
	org, err := m.svc.Get(ctx, domain.OwnerID(user))
	if err != nil {
		return Organization{}, err
	}
	loc, err := org.Location()
	if err != nil {
		return Organization{}, fmt.Errorf("organization %s time zone: %w", org.ID, err)
	}
	return Organization{ID: string(org.ID), Currency: org.Currency, Location: loc}, nil
}

// Count returns how many organizations there are (portal-stats spec).
func (m *Module) Count(ctx context.Context) (int64, error) { return m.svc.Count(ctx) }

type orgCtxKey struct{}

// WithOrg returns ctx carrying the request's organization, as
// RequireOrganization does. Other modules use it to test their handlers.
func WithOrg(ctx context.Context, org Organization) context.Context {
	return context.WithValue(ctx, orgCtxKey{}, org)
}

// From returns the organization of a request that passed RequireOrganization.
// It is the only source of an organization id for data endpoints
// (organization-data-access spec): never take one from the request.
func From(ctx context.Context) (Organization, bool) {
	org, ok := ctx.Value(orgCtxKey{}).(Organization)
	return org, ok && org.ID != ""
}

// RequireOrganization resolves the signed-in user's organization and puts it
// in the request context; without one it answers 409 organization_required.
// Mount it behind identity.RequireUser.
func (m *Module) RequireOrganization(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := identity.UserFrom(r.Context())
		if !ok {
			httpjson.WriteError(w, http.StatusUnauthorized, "unauthenticated", "Потрібно увійти")
			return
		}
		org, err := m.ForUser(r.Context(), user)
		switch {
		case errors.Is(err, ErrNotFound):
			httpjson.WriteError(w, http.StatusConflict, "organization_required", "Спершу створіть організацію")
		case err != nil:
			m.log.ErrorContext(r.Context(), "resolve organization failed", "error", err.Error())
			httpjson.WriteInternal(w)
		default:
			next.ServeHTTP(w, r.WithContext(WithOrg(r.Context(), org)))
		}
	})
}
