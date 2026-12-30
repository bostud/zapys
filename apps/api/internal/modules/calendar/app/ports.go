// Package app holds the calendar use cases and the ports they need.
package app

import (
	"context"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/calendar/domain"
)

// Repository stores records; every method but Count is scoped to one organization.
type Repository interface {
	Insert(ctx context.Context, org domain.OrgID, d domain.Details) (domain.Record, error)
	// Get, Save and Delete return domain.ErrNotFound for another org's id.
	Get(ctx context.Context, org domain.OrgID, id domain.ID) (domain.Record, error)
	// Save writes details and status.
	Save(ctx context.Context, r domain.Record) (domain.Record, error)
	Delete(ctx context.Context, org domain.OrgID, id domain.ID) error
	// InRange returns records starting in [r.From, r.To), by start then id.
	InRange(ctx context.Context, org domain.OrgID, r domain.Range) ([]domain.Record, error)
	// VisitStats aggregates the visits (domain.Record.IsVisit at now) of each
	// person; visit days are dates in loc. People without visits are absent.
	VisitStats(ctx context.Context, org domain.OrgID, ids []domain.PersonID, now time.Time, loc *time.Location) (map[domain.PersonID]VisitStats, error)
	// ServiceUsage counts the visits of each service starting in r, and the
	// last visit ever. Services without visits are absent.
	ServiceUsage(ctx context.Context, org domain.OrgID, ids []domain.ServiceID, r domain.Range, now time.Time) (map[domain.ServiceID]Usage, error)
	// Aggregate sums the records of the two periods for the comparison.
	Aggregate(ctx context.Context, org domain.OrgID, a, b domain.Range) (Aggregates, error)
	// Summary splits the scheduled records starting in r into finished
	// (domain.Record.IsFinished at now) and upcoming ones.
	Summary(ctx context.Context, org domain.OrgID, r domain.Range, now time.Time) (domain.Summary, error)
	// IncomeByDay sums the paid visits (domain.Record.IsVisit at now, price
	// above zero) starting in r per date in loc; days without any are absent.
	IncomeByDay(ctx context.Context, org domain.OrgID, r domain.Range, now time.Time, loc *time.Location) ([]DayAmount, error)
	// LatestIncome returns up to limit of those visits, latest first and then
	// by id downwards, and how many there are in total.
	LatestIncome(ctx context.Context, org domain.OrgID, r domain.Range, now time.Time, limit int) ([]domain.Record, int, error)
	// Count returns how many records all organizations have together, whatever
	// their status: the public total of the portal (portal-stats spec), the
	// only exception to the organization-data-access spec.
	Count(ctx context.Context) (int64, error)
}

// DayAmount is a date's sum in minor units; Day is midnight UTC.
type DayAmount struct {
	Day    time.Time
	Amount int64
}

// VisitStats is a person's visits: services, distinct days, the last one.
type VisitStats struct {
	Services    int
	Visits      int
	LastVisit   time.Time
	LastService domain.ServiceID
}

// Usage is a service's visit count in a period and its last visit ever.
type Usage struct {
	Count      int
	LastUsedAt *time.Time
}

// Totals are the scheduled records and their revenue.
type Totals struct {
	Records int
	Revenue int64
}

// PeriodAggregate is one period of the comparison.
type PeriodAggregate struct {
	Metrics   domain.Metrics
	ByService map[domain.ServiceID]Totals
}

// Aggregates are both periods of the comparison.
type Aggregates struct{ A, B PeriodAggregate }

// People is what the calendar needs from the people module.
type People interface {
	// Bookable is false for archived people and ids of other organizations.
	Bookable(ctx context.Context, org domain.OrgID, id domain.PersonID) (bool, error)
	// Names maps the organization's people (archived included) to names.
	Names(ctx context.Context, org domain.OrgID, ids []domain.PersonID) (map[domain.PersonID]string, error)
}

// Booking is what a new record takes from its service.
type Booking struct {
	Price    int64
	Duration int
}

// Services is what the calendar needs from the service catalog.
type Services interface {
	// ForBooking: ok is false for inactive services and other orgs' ids.
	ForBooking(ctx context.Context, org domain.OrgID, id domain.ServiceID) (b Booking, ok bool, err error)
	// Names maps the organization's services (inactive included) to names.
	Names(ctx context.Context, org domain.OrgID, ids []domain.ServiceID) (map[domain.ServiceID]string, error)
}
