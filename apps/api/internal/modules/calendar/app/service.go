package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/calendar/domain"
)

// MaxRange is the longest range ListRange returns: a month grid of six
// weeks. An hour more is allowed for a DST change inside the range.
const MaxRange = 42 * 24 * time.Hour

// View is a record with the names other sections show.
type View struct {
	domain.Record
	PersonName  string
	ServiceName string
}

// NewRecord is a creation request; nil price or duration take the service's.
type NewRecord struct {
	PersonID  domain.PersonID
	ServiceID domain.ServiceID
	StartsAt  time.Time
	Duration  *int
	Price     *int64
	Note      string
}

// Patch is a partial update; nil leaves a field unchanged. A changed service
// brings its price and duration unless they are given too.
type Patch struct {
	PersonID  *domain.PersonID
	ServiceID *domain.ServiceID
	StartsAt  *time.Time
	Duration  *int
	Price     *int64
	Note      *string
}

// ServiceComparison is one row of the comparison's service breakdown.
type ServiceComparison struct {
	ID      domain.ServiceID
	Name    string
	A, B    Totals
	Records domain.Diff
	Revenue domain.Diff
}

// Comparison of two periods (calendar-comparison spec).
type Comparison struct {
	// A and B are the compared ranges, trimmed when Trimmed.
	A, B     domain.Range
	Trimmed  bool
	MetricsA domain.Metrics
	MetricsB domain.Metrics
	Diff     domain.MetricsDiff
	Services []ServiceComparison
}

// Service implements the calendar use cases.
type Service struct {
	repo     Repository
	people   People
	services Services
	now      func() time.Time
}

func NewService(repo Repository, people People, services Services, now func() time.Time) *Service {
	return &Service{repo: repo, people: people, services: services, now: now}
}

// CountRecords returns how many records all organizations have together.
func (s *Service) CountRecords(ctx context.Context) (int64, error) { return s.repo.Count(ctx) }

func (s *Service) Create(ctx context.Context, org domain.OrgID, in NewRecord) (View, error) {
	d := domain.Draft{PersonID: in.PersonID, ServiceID: in.ServiceID, StartsAt: in.StartsAt, Note: in.Note}
	var fields []domain.FieldError
	if in.PersonID != "" {
		fe, err := s.checkPerson(ctx, org, in.PersonID)
		if err != nil {
			return View{}, err
		}
		fields = append(fields, fe...)
	}
	if in.ServiceID != "" {
		b, fe, err := s.checkService(ctx, org, in.ServiceID)
		if err != nil {
			return View{}, err
		}
		fields = append(fields, fe...)
		d.Price, d.Duration = b.Price, b.Duration
	}
	if in.Price != nil {
		d.Price = *in.Price
	}
	if in.Duration != nil {
		d.Duration = *in.Duration
	}
	details, err := validate(d, fields)
	if err != nil {
		return View{}, err
	}
	rec, err := s.repo.Insert(ctx, org, details)
	if err != nil {
		return View{}, fmt.Errorf("create record: %w", err)
	}
	return s.view(ctx, rec)
}

func (s *Service) Update(ctx context.Context, org domain.OrgID, id domain.ID, p Patch) (View, error) {
	rec, err := s.get(ctx, org, id)
	if err != nil {
		return View{}, err
	}
	d := domain.Draft(rec.Details)
	var fields []domain.FieldError
	// People and services are checked only when they change, so a record of
	// an archived person or an inactive service stays editable.
	if p.PersonID != nil && *p.PersonID != rec.PersonID {
		d.PersonID = *p.PersonID
		if d.PersonID != "" {
			fe, err := s.checkPerson(ctx, org, d.PersonID)
			if err != nil {
				return View{}, err
			}
			fields = append(fields, fe...)
		}
	}
	if p.ServiceID != nil && *p.ServiceID != rec.ServiceID {
		d.ServiceID = *p.ServiceID
		if d.ServiceID != "" {
			b, fe, err := s.checkService(ctx, org, d.ServiceID)
			if err != nil {
				return View{}, err
			}
			fields = append(fields, fe...)
			d.Price, d.Duration = b.Price, b.Duration
		}
	}
	if p.StartsAt != nil {
		d.StartsAt = *p.StartsAt
	}
	if p.Duration != nil {
		d.Duration = *p.Duration
	}
	if p.Price != nil {
		d.Price = *p.Price
	}
	if p.Note != nil {
		d.Note = *p.Note
	}
	if rec.Details, err = validate(d, fields); err != nil {
		return View{}, err
	}
	return s.save(ctx, rec)
}

func (s *Service) Cancel(ctx context.Context, org domain.OrgID, id domain.ID) (View, error) {
	return s.transition(ctx, org, id, domain.Record.Cancel)
}

func (s *Service) Restore(ctx context.Context, org domain.OrgID, id domain.ID) (View, error) {
	return s.transition(ctx, org, id, domain.Record.Restore)
}

func (s *Service) transition(ctx context.Context, org domain.OrgID, id domain.ID, to func(domain.Record) (domain.Record, error)) (View, error) {
	rec, err := s.get(ctx, org, id)
	if err != nil {
		return View{}, err
	}
	if rec, err = to(rec); err != nil {
		return View{}, err
	}
	return s.save(ctx, rec)
}

// Delete removes a record for good.
func (s *Service) Delete(ctx context.Context, org domain.OrgID, id domain.ID) error {
	if err := s.repo.Delete(ctx, org, id); err != nil {
		return fmt.Errorf("delete record: %w", err)
	}
	return nil
}

// ListRange returns the records starting in r with names, at most MaxRange.
func (s *Service) ListRange(ctx context.Context, org domain.OrgID, r domain.Range) ([]View, error) {
	switch {
	case !r.To.After(r.From):
		return nil, domain.Invalid("to", "invalid")
	case r.To.Sub(r.From) > MaxRange+time.Hour:
		return nil, domain.Invalid("to", "too_long")
	}
	recs, err := s.repo.InRange(ctx, org, r)
	if err != nil {
		return nil, fmt.Errorf("list records: %w", err)
	}
	return s.views(ctx, org, recs)
}

// Compare compares two periods; with sameElapsed, a current A and its B are
// cut to the same elapsed part (domain.TrimToElapsed).
func (s *Service) Compare(ctx context.Context, org domain.OrgID, a, b domain.Range, sameElapsed bool) (Comparison, error) {
	c := Comparison{A: a, B: b}
	if sameElapsed && a.Contains(s.now()) {
		c.A, c.B = domain.TrimToElapsed(a, b, s.now())
		c.Trimmed = true
	}
	agg, err := s.repo.Aggregate(ctx, org, c.A, c.B)
	if err != nil {
		return Comparison{}, fmt.Errorf("compare: %w", err)
	}
	c.MetricsA, c.MetricsB = agg.A.Metrics, agg.B.Metrics
	c.Diff = domain.CompareMetrics(c.MetricsA, c.MetricsB)

	// Services with records in either period, inactive ones included.
	var ids []domain.ServiceID
	seen := map[domain.ServiceID]bool{}
	for _, by := range []map[domain.ServiceID]Totals{agg.A.ByService, agg.B.ByService} {
		for id, t := range by {
			if t != (Totals{}) && !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	names, err := s.services.Names(ctx, org, ids)
	if err != nil {
		return Comparison{}, fmt.Errorf("compare: service names: %w", err)
	}
	for _, id := range ids {
		ta, tb := agg.A.ByService[id], agg.B.ByService[id]
		c.Services = append(c.Services, ServiceComparison{
			ID: id, Name: names[id], A: ta, B: tb,
			Records: domain.DiffOf(int64(ta.Records), int64(tb.Records)),
			Revenue: domain.DiffOf(ta.Revenue, tb.Revenue),
		})
	}
	// Busiest first, then by name.
	slices.SortFunc(c.Services, func(x, y ServiceComparison) int {
		return cmp.Or(cmp.Compare(y.A.Records+y.B.Records, x.A.Records+x.B.Records), cmp.Compare(x.Name, y.Name))
	})
	return c, nil
}

// Summary splits the records starting in r into finished and upcoming at
// the service's clock (calendar-summary spec).
func (s *Service) Summary(ctx context.Context, org domain.OrgID, r domain.Range) (domain.Summary, error) {
	sum, err := s.repo.Summary(ctx, org, r, s.now())
	if err != nil {
		return domain.Summary{}, fmt.Errorf("summary: %w", err)
	}
	return sum, nil
}

// VisitStats is the people activity source: visits per person.
func (s *Service) VisitStats(ctx context.Context, org domain.OrgID, ids []domain.PersonID, loc *time.Location) (map[domain.PersonID]VisitStats, error) {
	stats, err := s.repo.VisitStats(ctx, org, ids, s.now(), loc)
	if err != nil {
		return nil, fmt.Errorf("visit stats: %w", err)
	}
	return stats, nil
}

// ServiceUsage is the service catalog usage source: visits per service.
func (s *Service) ServiceUsage(ctx context.Context, org domain.OrgID, ids []domain.ServiceID, r domain.Range) (map[domain.ServiceID]Usage, error) {
	usage, err := s.repo.ServiceUsage(ctx, org, ids, r, s.now())
	if err != nil {
		return nil, fmt.Errorf("service usage: %w", err)
	}
	return usage, nil
}

// IncomeByDay sums the paid visits per date (for the finance module).
func (s *Service) IncomeByDay(ctx context.Context, org domain.OrgID, r domain.Range, loc *time.Location) ([]DayAmount, error) {
	return s.repo.IncomeByDay(ctx, org, r, s.now(), loc)
}

// LatestIncome returns up to limit paid visits, latest first, and how many
// there are in total (for the finance module).
func (s *Service) LatestIncome(ctx context.Context, org domain.OrgID, r domain.Range, limit int) ([]View, int, error) {
	recs, total, err := s.repo.LatestIncome(ctx, org, r, s.now(), limit)
	if err != nil {
		return nil, 0, err
	}
	views, err := s.views(ctx, org, recs)
	return views, total, err
}

// ServiceNames maps service ids to names (for the people activity source).
func (s *Service) ServiceNames(ctx context.Context, org domain.OrgID, ids []domain.ServiceID) (map[domain.ServiceID]string, error) {
	return s.services.Names(ctx, org, ids)
}

// --- helpers ----------------------------------------------------------------

func (s *Service) checkPerson(ctx context.Context, org domain.OrgID, id domain.PersonID) ([]domain.FieldError, error) {
	ok, err := s.people.Bookable(ctx, org, id)
	if err != nil {
		return nil, fmt.Errorf("check person: %w", err)
	}
	if !ok {
		return []domain.FieldError{{Field: "personId", Code: "not_found"}}, nil
	}
	return nil, nil
}

func (s *Service) checkService(ctx context.Context, org domain.OrgID, id domain.ServiceID) (Booking, []domain.FieldError, error) {
	b, ok, err := s.services.ForBooking(ctx, org, id)
	if err != nil {
		return Booking{}, nil, fmt.Errorf("check service: %w", err)
	}
	if !ok {
		// Keep the draft valid for the other checks.
		return Booking{Duration: domain.MinDuration}, []domain.FieldError{{Field: "serviceId", Code: "not_found"}}, nil
	}
	return b, nil, nil
}

// validate merges reference errors with the draft's own.
func validate(d domain.Draft, fields []domain.FieldError) (domain.Details, error) {
	details, err := d.Validate()
	var ve *domain.ValidationError
	if errors.As(err, &ve) {
		fields = append(fields, ve.Fields...)
	}
	if len(fields) > 0 {
		return domain.Details{}, &domain.ValidationError{Fields: fields}
	}
	return details, nil
}

func (s *Service) get(ctx context.Context, org domain.OrgID, id domain.ID) (domain.Record, error) {
	rec, err := s.repo.Get(ctx, org, id)
	if err != nil {
		return domain.Record{}, fmt.Errorf("get record: %w", err)
	}
	return rec, nil
}

func (s *Service) save(ctx context.Context, rec domain.Record) (View, error) {
	saved, err := s.repo.Save(ctx, rec)
	if err != nil {
		return View{}, fmt.Errorf("save record: %w", err)
	}
	return s.view(ctx, saved)
}

func (s *Service) view(ctx context.Context, rec domain.Record) (View, error) {
	views, err := s.views(ctx, rec.Org, []domain.Record{rec})
	if err != nil {
		return View{}, err
	}
	return views[0], nil
}

func (s *Service) views(ctx context.Context, org domain.OrgID, recs []domain.Record) ([]View, error) {
	pids := make([]domain.PersonID, 0, len(recs))
	sids := make([]domain.ServiceID, 0, len(recs))
	for _, r := range recs {
		pids = append(pids, r.PersonID)
		sids = append(sids, r.ServiceID)
	}
	slices.Sort(pids)
	slices.Sort(sids)
	people, err := s.people.Names(ctx, org, slices.Compact(pids))
	if err != nil {
		return nil, fmt.Errorf("person names: %w", err)
	}
	services, err := s.services.Names(ctx, org, slices.Compact(sids))
	if err != nil {
		return nil, fmt.Errorf("service names: %w", err)
	}
	out := make([]View, len(recs))
	for i, r := range recs {
		out[i] = View{Record: r, PersonName: people[r.PersonID], ServiceName: services[r.ServiceID]}
	}
	return out, nil
}
