// Package app holds the service catalog use cases and the ports they need.
package app

import (
	"context"
	"fmt"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/services/domain"
)

// Repository stores services.
type Repository interface {
	// Insert returns domain.ErrNameTaken if the name key is used in the org.
	Insert(ctx context.Context, org domain.OrgID, d domain.Details) (domain.Service, error)
	// Get returns domain.ErrNotFound if the id is not a service of the org.
	Get(ctx context.Context, org domain.OrgID, id domain.ID) (domain.Service, error)
	// Save writes details and the active flag (ErrNotFound, ErrNameTaken).
	Save(ctx context.Context, s domain.Service) (domain.Service, error)
	// List returns services ordered by name (Ukrainian alphabet), then id.
	List(ctx context.Context, org domain.OrgID, activeOnly bool) ([]domain.Service, error)
	// ByIDs returns those ids that are services of the org, in any order.
	ByIDs(ctx context.Context, org domain.OrgID, ids []domain.ID) ([]domain.Service, error)
}

// Range is a half-open time interval [From, To).
type Range struct{ From, To time.Time }

// Usage is how often a service was used in a range, and when last ever.
type Usage struct {
	Count      int
	LastUsedAt *time.Time
}

// UsageSource provides usage from the records that use services (the
// calendar, wired in bootstrap). Missing ids mean no usage.
type UsageSource interface {
	ForServices(ctx context.Context, org domain.OrgID, ids []domain.ID, r Range) (map[domain.ID]Usage, error)
}

// NoUsage is the UsageSource until the calendar exists.
type NoUsage struct{}

func (NoUsage) ForServices(context.Context, domain.OrgID, []domain.ID, Range) (map[domain.ID]Usage, error) {
	return nil, nil
}

// Patch is a partial update; nil leaves a field unchanged.
type Patch struct {
	Name     *string
	Price    *int64
	Duration *int
}

// ListQuery selects services and the usage period.
type ListQuery struct {
	// All includes inactive services.
	All   bool
	Range Range
}

// Row is a service with its usage in the queried period.
type Row struct {
	domain.Service
	Usage       Usage
	MostPopular bool
}

// Service implements the service catalog use cases.
type Service struct {
	repo  Repository
	usage UsageSource
}

func NewService(repo Repository) *Service { return &Service{repo: repo, usage: NoUsage{}} }

// SetUsageSource plugs in where usage comes from.
func (s *Service) SetUsageSource(u UsageSource) { s.usage = u }

func (s *Service) Create(ctx context.Context, org domain.OrgID, d domain.Draft) (domain.Service, error) {
	details, err := d.Validate()
	if err != nil {
		return domain.Service{}, err
	}
	svc, err := s.repo.Insert(ctx, org, details)
	if err != nil {
		return domain.Service{}, fmt.Errorf("create service: %w", err)
	}
	return svc, nil
}

func (s *Service) Get(ctx context.Context, org domain.OrgID, id domain.ID) (domain.Service, error) {
	svc, err := s.repo.Get(ctx, org, id)
	if err != nil {
		return domain.Service{}, fmt.Errorf("get service: %w", err)
	}
	return svc, nil
}

func (s *Service) Update(ctx context.Context, org domain.OrgID, id domain.ID, p Patch) (domain.Service, error) {
	svc, err := s.Get(ctx, org, id)
	if err != nil {
		return domain.Service{}, err
	}
	d := domain.Draft(svc.Details)
	if p.Name != nil {
		d.Name = *p.Name
	}
	if p.Price != nil {
		d.Price = *p.Price
	}
	if p.Duration != nil {
		d.Duration = *p.Duration
	}
	if svc.Details, err = d.Validate(); err != nil {
		return domain.Service{}, err
	}
	return s.save(ctx, svc)
}

// SetActive deactivates or activates a service.
func (s *Service) SetActive(ctx context.Context, org domain.OrgID, id domain.ID, active bool) (domain.Service, error) {
	svc, err := s.Get(ctx, org, id)
	if err != nil {
		return domain.Service{}, err
	}
	svc.Active = active
	return s.save(ctx, svc)
}

func (s *Service) save(ctx context.Context, svc domain.Service) (domain.Service, error) {
	saved, err := s.repo.Save(ctx, svc)
	if err != nil {
		return domain.Service{}, fmt.Errorf("save service: %w", err)
	}
	return saved, nil
}

// List returns the services with usage in q.Range. The most popular are
// those with the highest non-zero count (all of them on a tie).
func (s *Service) List(ctx context.Context, org domain.OrgID, q ListQuery) ([]Row, error) {
	services, err := s.repo.List(ctx, org, !q.All)
	if err != nil {
		return nil, fmt.Errorf("list services: %w", err)
	}
	ids := make([]domain.ID, len(services))
	for i, svc := range services {
		ids[i] = svc.ID
	}
	usage, err := s.usage.ForServices(ctx, org, ids, q.Range)
	if err != nil {
		return nil, fmt.Errorf("service usage: %w", err)
	}
	rows := make([]Row, len(services))
	top := 0
	for i, svc := range services {
		rows[i] = Row{Service: svc, Usage: usage[svc.ID]}
		top = max(top, rows[i].Usage.Count)
	}
	for i := range rows {
		rows[i].MostPopular = top > 0 && rows[i].Usage.Count == top
	}
	return rows, nil
}

// ForBooking returns a service a new calendar record may use:
// domain.ErrNotFound if it is not the org's, domain.ErrInactive if inactive.
func (s *Service) ForBooking(ctx context.Context, org domain.OrgID, id domain.ID) (domain.Service, error) {
	svc, err := s.Get(ctx, org, id)
	if err != nil {
		return domain.Service{}, err
	}
	if !svc.Active {
		return domain.Service{}, domain.ErrInactive
	}
	return svc, nil
}

// Names maps those ids that are services of the org (inactive included) to
// their names.
func (s *Service) Names(ctx context.Context, org domain.OrgID, ids []domain.ID) (map[domain.ID]string, error) {
	services, err := s.repo.ByIDs(ctx, org, ids)
	if err != nil {
		return nil, fmt.Errorf("service names: %w", err)
	}
	out := make(map[domain.ID]string, len(services))
	for _, svc := range services {
		out[svc.ID] = svc.Name
	}
	return out, nil
}
