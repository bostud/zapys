// Package people is the public facade of the people module (ADR-0003): the
// organization's people (clients). Calendar and sales check people through
// it, and feed back activity through the source ports.
package people

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"

	peoplehttp "github.com/bostud/zapys/apps/api/internal/modules/people/adapters/http"
	"github.com/bostud/zapys/apps/api/internal/modules/people/adapters/phone"
	peoplepg "github.com/bostud/zapys/apps/api/internal/modules/people/adapters/postgres"
	"github.com/bostud/zapys/apps/api/internal/modules/people/app"
	"github.com/bostud/zapys/apps/api/internal/modules/people/domain"
)

// ErrNotFound: no such person in the organization.
var ErrNotFound = domain.ErrNotFound

// Types other modules use to provide activity (wired in bootstrap).
type (
	OrgID               = domain.OrgID
	PersonID            = domain.ID
	Event               = app.Event
	VisitActivity       = app.VisitActivity
	SaleActivity        = app.SaleActivity
	VisitActivitySource = app.VisitActivitySource
	SaleActivitySource  = app.SaleActivitySource
)

// Deps are the infrastructure handles the module needs.
type Deps struct {
	Postgres *pgxpool.Pool
	Log      *slog.Logger
}

// Module is the wired people module.
type Module struct {
	svc *app.Service
	log *slog.Logger
}

// New wires the module with empty activity sources; SetActivitySources
// plugs in calendar and sales once they exist.
func New(d Deps) *Module {
	svc := app.NewService(peoplepg.NewPeople(d.Postgres), phone.Normalize, app.NoVisits{}, app.NoSales{})
	return &Module{svc: svc, log: d.Log}
}

// RegisterHTTP mounts /api/people; mount it behind RequireOrganization.
func (m *Module) RegisterHTTP(mux *http.ServeMux) { peoplehttp.Register(mux, m.svc, m.log) }

// SetActivitySources replaces the visit and/or sales source (nil keeps one).
func (m *Module) SetActivitySources(visits VisitActivitySource, sales SaleActivitySource) {
	m.svc.SetActivitySources(visits, sales)
}

// Exists reports whether the person is active (new records may use only
// active people); ErrNotFound if the id is not a person of the organization.
func (m *Module) Exists(ctx context.Context, orgID, id string) (bool, error) {
	return m.svc.Exists(ctx, domain.OrgID(orgID), domain.ID(id))
}

// Names returns the full names of those ids that are people of the
// organization (archived included), for display in other sections.
func (m *Module) Names(ctx context.Context, orgID string, ids []string) (map[string]string, error) {
	pids := make([]domain.ID, len(ids))
	for i, id := range ids {
		pids[i] = domain.ID(id)
	}
	refs, err := m.svc.Refs(ctx, domain.OrgID(orgID), pids)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(refs))
	for id, ref := range refs {
		out[string(id)] = ref.FullName
	}
	return out, nil
}
