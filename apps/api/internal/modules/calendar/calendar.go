// Package calendar is the public facade of the calendar module (ADR-0003):
// records of who gets which service when. It checks people and services
// through the ports below and is the visit source for both (wired in
// bootstrap).
package calendar

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	calendarhttp "github.com/bostud/zapys/apps/api/internal/modules/calendar/adapters/http"
	calendarpg "github.com/bostud/zapys/apps/api/internal/modules/calendar/adapters/postgres"
	"github.com/bostud/zapys/apps/api/internal/modules/calendar/app"
	"github.com/bostud/zapys/apps/api/internal/modules/calendar/domain"
)

// People is what the calendar needs from the people module.
type People interface {
	// Bookable is false for archived people and other organizations' ids.
	Bookable(ctx context.Context, orgID, id string) (bool, error)
	// Names maps the organization's people (archived included) to names.
	Names(ctx context.Context, orgID string, ids []string) (map[string]string, error)
}

// Booking is what a new record takes from its service.
type Booking = app.Booking

// Services is what the calendar needs from the service catalog.
type Services interface {
	// ForBooking: ok is false for inactive services and other orgs' ids.
	ForBooking(ctx context.Context, orgID, id string) (b Booking, ok bool, err error)
	// Names maps the organization's services (inactive included) to names.
	Names(ctx context.Context, orgID string, ids []string) (map[string]string, error)
}

// VisitStats are a person's visits (calendar spec «Візит»).
type VisitStats struct {
	// Services: visits; Visits: distinct visit days in the organization's zone.
	Services, Visits int
	LastVisit        time.Time
	LastServiceID    string
}

// Usage is a service's visits in a period and its last visit ever.
type Usage = app.Usage

// Deps are the module's infrastructure and the modules it books with.
type Deps struct {
	Postgres *pgxpool.Pool
	Log      *slog.Logger
	People   People
	Services Services
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

// Module is the wired calendar module.
type Module struct {
	svc *app.Service
	log *slog.Logger
	now func() time.Time
}

func New(d Deps) *Module {
	now := d.Now
	if now == nil {
		now = time.Now
	}
	svc := app.NewService(calendarpg.NewRecords(d.Postgres), people{d.People}, services{d.Services}, now)
	return &Module{svc: svc, log: d.Log, now: now}
}

// RegisterHTTP mounts /api/calendar; mount it behind RequireOrganization.
func (m *Module) RegisterHTTP(mux *http.ServeMux) { calendarhttp.Register(mux, m.svc, m.log, m.now) }

// VisitStats returns the visits of each person with any; visit days are
// dates in loc (the organization's zone).
func (m *Module) VisitStats(ctx context.Context, orgID string, loc *time.Location, personIDs []string) (map[string]VisitStats, error) {
	stats, err := m.svc.VisitStats(ctx, domain.OrgID(orgID), ids[domain.PersonID](personIDs), loc)
	if err != nil {
		return nil, err
	}
	out := make(map[string]VisitStats, len(stats))
	for id, s := range stats {
		out[string(id)] = VisitStats{Services: s.Services, Visits: s.Visits, LastVisit: s.LastVisit, LastServiceID: string(s.LastService)}
	}
	return out, nil
}

// ServiceUsage returns the visits of each used service starting in
// [from, to), and its last visit ever.
func (m *Module) ServiceUsage(ctx context.Context, orgID string, serviceIDs []string, from, to time.Time) (map[string]Usage, error) {
	usage, err := m.svc.ServiceUsage(ctx, domain.OrgID(orgID), ids[domain.ServiceID](serviceIDs), domain.Range{From: from, To: to})
	if err != nil {
		return nil, err
	}
	out := make(map[string]Usage, len(usage))
	for id, u := range usage {
		out[string(id)] = u
	}
	return out, nil
}

// DayAmount is a date's sum in minor units; Day is midnight UTC.
type DayAmount = app.DayAmount

// PaidVisit is a visit with a price, as income of the organization.
type PaidVisit struct {
	ID          string
	At          time.Time
	Price       int64
	PersonName  string
	ServiceName string
}

// IncomeByDay sums the paid visits starting in [from, to) per date in loc.
func (m *Module) IncomeByDay(ctx context.Context, orgID string, from, to time.Time, loc *time.Location) ([]DayAmount, error) {
	return m.svc.IncomeByDay(ctx, domain.OrgID(orgID), domain.Range{From: from, To: to}, loc)
}

// LatestIncome returns up to limit paid visits starting in [from, to),
// latest first and then by id downwards, and how many there are in total.
func (m *Module) LatestIncome(ctx context.Context, orgID string, from, to time.Time, limit int) ([]PaidVisit, int, error) {
	views, total, err := m.svc.LatestIncome(ctx, domain.OrgID(orgID), domain.Range{From: from, To: to}, limit)
	if err != nil {
		return nil, 0, err
	}
	out := make([]PaidVisit, len(views))
	for i, v := range views {
		out[i] = PaidVisit{ID: string(v.ID), At: v.StartsAt, Price: v.Price, PersonName: v.PersonName, ServiceName: v.ServiceName}
	}
	return out, total, nil
}

// CountRecords returns how many records all organizations have together,
// whatever their status (portal-stats spec).
func (m *Module) CountRecords(ctx context.Context) (int64, error) { return m.svc.CountRecords(ctx) }

func ids[T ~string](in []string) []T {
	out := make([]T, len(in))
	for i, s := range in {
		out[i] = T(s)
	}
	return out
}

func names[T ~string](in map[string]string) map[T]string {
	out := make(map[T]string, len(in))
	for id, n := range in {
		out[T(id)] = n
	}
	return out
}

func strs[T ~string](in []T) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = string(s)
	}
	return out
}

// people and services adapt the string-keyed facade ports to the app ports.
type people struct{ p People }

func (a people) Bookable(ctx context.Context, org domain.OrgID, id domain.PersonID) (bool, error) {
	return a.p.Bookable(ctx, string(org), string(id))
}

func (a people) Names(ctx context.Context, org domain.OrgID, in []domain.PersonID) (map[domain.PersonID]string, error) {
	got, err := a.p.Names(ctx, string(org), strs(in))
	return names[domain.PersonID](got), err
}

type services struct{ s Services }

func (a services) ForBooking(ctx context.Context, org domain.OrgID, id domain.ServiceID) (Booking, bool, error) {
	return a.s.ForBooking(ctx, string(org), string(id))
}

func (a services) Names(ctx context.Context, org domain.OrgID, in []domain.ServiceID) (map[domain.ServiceID]string, error) {
	got, err := a.s.Names(ctx, string(org), strs(in))
	return names[domain.ServiceID](got), err
}
