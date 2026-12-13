// Package services is the public facade of the service catalog module
// (ADR-0003). The calendar books services through it and feeds back their
// usage through UsageSource (wired in bootstrap).
package services

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	serviceshttp "github.com/bostud/zapys/apps/api/internal/modules/services/adapters/http"
	servicespg "github.com/bostud/zapys/apps/api/internal/modules/services/adapters/postgres"
	"github.com/bostud/zapys/apps/api/internal/modules/services/app"
	"github.com/bostud/zapys/apps/api/internal/modules/services/domain"
)

var (
	// ErrNotFound: no such service in the organization.
	ErrNotFound = domain.ErrNotFound
	// ErrInactive: the service exists but new records may not use it.
	ErrInactive = domain.ErrInactive
)

// Range is a half-open time interval [From, To).
type Range = app.Range

// Usage is how often a service was used in a range, and when last ever.
type Usage = app.Usage

// UsageSource provides usage by service id; missing ids mean no usage.
type UsageSource interface {
	ForServices(ctx context.Context, orgID string, ids []string, r Range) (map[string]Usage, error)
}

// Booking is what a calendar record takes from its service.
type Booking struct {
	Name string
	// Price in minor units; Duration in minutes.
	Price    int64
	Duration int
}

// Deps are the infrastructure handles the module needs.
type Deps struct {
	Postgres *pgxpool.Pool
	Log      *slog.Logger
}

// Module is the wired service catalog module.
type Module struct {
	svc *app.Service
	log *slog.Logger
}

// New wires the module with no usage; SetUsageSource plugs in the calendar.
func New(d Deps) *Module {
	return &Module{svc: app.NewService(servicespg.NewServices(d.Postgres)), log: d.Log}
}

// RegisterHTTP mounts /api/services; mount it behind RequireOrganization.
func (m *Module) RegisterHTTP(mux *http.ServeMux) {
	serviceshttp.Register(mux, m.svc, m.log, time.Now)
}

// SetUsageSource replaces where usage comes from.
func (m *Module) SetUsageSource(u UsageSource) { m.svc.SetUsageSource(usageAdapter{u}) }

// ForBooking returns an active service of the organization: ErrNotFound or
// ErrInactive otherwise.
func (m *Module) ForBooking(ctx context.Context, orgID, id string) (Booking, error) {
	s, err := m.svc.ForBooking(ctx, domain.OrgID(orgID), domain.ID(id))
	if err != nil {
		return Booking{}, err
	}
	return Booking{Name: s.Name, Price: s.Price, Duration: s.Duration}, nil
}

// Names maps those ids that are services of the organization (inactive
// included) to their names.
func (m *Module) Names(ctx context.Context, orgID string, ids []string) (map[string]string, error) {
	sids := make([]domain.ID, len(ids))
	for i, id := range ids {
		sids[i] = domain.ID(id)
	}
	names, err := m.svc.Names(ctx, domain.OrgID(orgID), sids)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(names))
	for id, n := range names {
		out[string(id)] = n
	}
	return out, nil
}

// usageAdapter turns the string-keyed facade port into the app port.
type usageAdapter struct{ src UsageSource }

func (a usageAdapter) ForServices(ctx context.Context, org domain.OrgID, ids []domain.ID, r app.Range) (map[domain.ID]app.Usage, error) {
	strs := make([]string, len(ids))
	for i, id := range ids {
		strs[i] = string(id)
	}
	got, err := a.src.ForServices(ctx, string(org), strs, r)
	if err != nil {
		return nil, err
	}
	out := make(map[domain.ID]app.Usage, len(got))
	for id, u := range got {
		out[domain.ID(id)] = u
	}
	return out, nil
}
