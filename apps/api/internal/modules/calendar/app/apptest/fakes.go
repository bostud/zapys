// Package apptest has test doubles for the calendar use cases.
package apptest

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/calendar/app"
	"github.com/bostud/zapys/apps/api/internal/modules/calendar/domain"
)

// MemRepo is an in-memory app.Repository; the aggregates are canned.
type MemRepo struct {
	mu      sync.Mutex
	seq     int
	Records map[domain.ID]domain.Record

	// Canned results, and the ranges Aggregate was asked for.
	Aggregates     app.Aggregates
	AskedA, AskedB domain.Range
	Stats          map[domain.PersonID]app.VisitStats
	Usage          map[domain.ServiceID]app.Usage
	// Canned summary, and the range and moment Summary was asked for.
	Sum      domain.Summary
	SumRange domain.Range
	SumNow   time.Time
}

// NewMemRepo returns an empty repository.
func NewMemRepo() *MemRepo { return &MemRepo{Records: map[domain.ID]domain.Record{}} }

func (r *MemRepo) Insert(_ context.Context, org domain.OrgID, d domain.Details) (domain.Record, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seq++
	rec := domain.Record{ID: domain.ID(fmt.Sprintf("r%03d", r.seq)), Org: org, Details: d, Status: domain.Scheduled, CreatedAt: time.Now()}
	r.Records[rec.ID] = rec
	return rec, nil
}

func (r *MemRepo) Get(_ context.Context, org domain.OrgID, id domain.ID) (domain.Record, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, ok := r.Records[id]
	if !ok || rec.Org != org {
		return domain.Record{}, domain.ErrNotFound
	}
	return rec, nil
}

func (r *MemRepo) Save(c context.Context, rec domain.Record) (domain.Record, error) {
	if _, err := r.Get(c, rec.Org, rec.ID); err != nil {
		return domain.Record{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Records[rec.ID] = rec
	return rec, nil
}

func (r *MemRepo) Delete(c context.Context, org domain.OrgID, id domain.ID) error {
	if _, err := r.Get(c, org, id); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.Records, id)
	return nil
}

func (r *MemRepo) InRange(_ context.Context, org domain.OrgID, rg domain.Range) ([]domain.Record, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []domain.Record
	for _, rec := range r.Records {
		if rec.Org == org && rg.Contains(rec.StartsAt) {
			out = append(out, rec)
		}
	}
	slices.SortFunc(out, func(a, b domain.Record) int { return a.StartsAt.Compare(b.StartsAt) })
	return out, nil
}

func (r *MemRepo) VisitStats(context.Context, domain.OrgID, []domain.PersonID, time.Time, *time.Location) (map[domain.PersonID]app.VisitStats, error) {
	return r.Stats, nil
}

func (r *MemRepo) ServiceUsage(context.Context, domain.OrgID, []domain.ServiceID, domain.Range, time.Time) (map[domain.ServiceID]app.Usage, error) {
	return r.Usage, nil
}

func (r *MemRepo) Aggregate(_ context.Context, _ domain.OrgID, a, b domain.Range) (app.Aggregates, error) {
	r.AskedA, r.AskedB = a, b
	return r.Aggregates, nil
}

func (r *MemRepo) Summary(_ context.Context, _ domain.OrgID, rg domain.Range, now time.Time) (domain.Summary, error) {
	r.SumRange, r.SumNow = rg, now
	return r.Sum, nil
}

func (r *MemRepo) IncomeByDay(context.Context, domain.OrgID, domain.Range, time.Time, *time.Location) ([]app.DayAmount, error) {
	return nil, nil
}

func (r *MemRepo) LatestIncome(context.Context, domain.OrgID, domain.Range, time.Time, int) ([]domain.Record, int, error) {
	return nil, 0, nil
}

func (r *MemRepo) Count(context.Context) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return int64(len(r.Records)), nil
}

// Person is a person of People.
type Person struct {
	Org      domain.OrgID
	Name     string
	Archived bool
}

// People is a fixed app.People.
type People map[domain.PersonID]Person

func (p People) Bookable(_ context.Context, org domain.OrgID, id domain.PersonID) (bool, error) {
	x, ok := p[id]
	return ok && x.Org == org && !x.Archived, nil
}

func (p People) Names(_ context.Context, org domain.OrgID, ids []domain.PersonID) (map[domain.PersonID]string, error) {
	out := map[domain.PersonID]string{}
	for _, id := range ids {
		if x, ok := p[id]; ok && x.Org == org {
			out[id] = x.Name
		}
	}
	return out, nil
}

// Service is a service of Services.
type Service struct {
	Org    domain.OrgID
	Name   string
	Active bool
	app.Booking
}

// Services is a fixed app.Services.
type Services map[domain.ServiceID]Service

func (s Services) ForBooking(_ context.Context, org domain.OrgID, id domain.ServiceID) (app.Booking, bool, error) {
	x, ok := s[id]
	if !ok || x.Org != org || !x.Active {
		return app.Booking{}, false, nil
	}
	return x.Booking, true, nil
}

func (s Services) Names(_ context.Context, org domain.OrgID, ids []domain.ServiceID) (map[domain.ServiceID]string, error) {
	out := map[domain.ServiceID]string{}
	for _, id := range ids {
		if x, ok := s[id]; ok && x.Org == org {
			out[id] = x.Name
		}
	}
	return out, nil
}

var (
	_ app.Repository = (*MemRepo)(nil)
	_ app.People     = People(nil)
	_ app.Services   = Services(nil)
)
