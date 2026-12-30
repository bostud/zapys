// Package app holds the expenses use cases and the port they need.
package app

import (
	"context"
	"fmt"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/expenses/domain"
)

// Repository stores expenses. Every method is scoped to one organization:
// another organization's expense is domain.ErrNotFound.
type Repository interface {
	Insert(ctx context.Context, org domain.OrgID, d domain.Details) (domain.Expense, error)
	Get(ctx context.Context, org domain.OrgID, id domain.ID) (domain.Expense, error)
	// Save writes the details.
	Save(ctx context.Context, e domain.Expense) (domain.Expense, error)
	Delete(ctx context.Context, org domain.OrgID, id domain.ID) error
	// List returns a page of the matching expenses, latest date first and
	// then last added first, with the totals of all matching ones.
	List(ctx context.Context, org domain.OrgID, q Query) (Page, error)
	// ByDay sums the expenses of each date in [from, to] that has any, in order.
	ByDay(ctx context.Context, org domain.OrgID, from, to time.Time) ([]DayAmount, error)
}

// Query selects a page of expenses.
type Query struct {
	domain.Filter
	Limit, Offset int
}

// Page is one page of expenses; the totals cover every matching expense.
type Page struct {
	Items       []domain.Expense
	Total       int
	TotalAmount int64
}

// DayAmount is a date's sum in minor units.
type DayAmount struct {
	Day    time.Time
	Amount int64
}

// Patch is a partial update; nil leaves a field unchanged.
type Patch struct {
	SpentOn *time.Time
	Amount  *int64
	Purpose *string
}

// Service implements the expenses use cases.
type Service struct {
	repo Repository
	now  func() time.Time
}

func NewService(repo Repository, now func() time.Time) *Service {
	return &Service{repo: repo, now: now}
}

// Create adds an expense; loc is the organization's zone, which decides
// what today is.
func (s *Service) Create(ctx context.Context, org domain.OrgID, d domain.Draft, loc *time.Location) (domain.Expense, error) {
	details, err := d.Validate(domain.Today(s.now(), loc))
	if err != nil {
		return domain.Expense{}, err
	}
	e, err := s.repo.Insert(ctx, org, details)
	if err != nil {
		return domain.Expense{}, fmt.Errorf("create expense: %w", err)
	}
	return e, nil
}

// Get returns one expense.
func (s *Service) Get(ctx context.Context, org domain.OrgID, id domain.ID) (domain.Expense, error) {
	e, err := s.repo.Get(ctx, org, id)
	if err != nil {
		return domain.Expense{}, fmt.Errorf("get expense: %w", err)
	}
	return e, nil
}

// Update changes the given fields.
func (s *Service) Update(ctx context.Context, org domain.OrgID, id domain.ID, p Patch, loc *time.Location) (domain.Expense, error) {
	e, err := s.Get(ctx, org, id)
	if err != nil {
		return domain.Expense{}, err
	}
	d := domain.Draft(e.Details)
	if p.SpentOn != nil {
		d.SpentOn = *p.SpentOn
	}
	if p.Amount != nil {
		d.Amount = *p.Amount
	}
	if p.Purpose != nil {
		d.Purpose = *p.Purpose
	}
	if e.Details, err = d.Validate(domain.Today(s.now(), loc)); err != nil {
		return domain.Expense{}, err
	}
	saved, err := s.repo.Save(ctx, e)
	if err != nil {
		return domain.Expense{}, fmt.Errorf("update expense: %w", err)
	}
	return saved, nil
}

// Delete removes an expense for good.
func (s *Service) Delete(ctx context.Context, org domain.OrgID, id domain.ID) error {
	if err := s.repo.Delete(ctx, org, id); err != nil {
		return fmt.Errorf("delete expense: %w", err)
	}
	return nil
}

// List returns a page of the expenses that match the filter.
func (s *Service) List(ctx context.Context, org domain.OrgID, q Query) (Page, error) {
	if err := q.Validate(); err != nil {
		return Page{}, err
	}
	p, err := s.repo.List(ctx, org, q)
	if err != nil {
		return Page{}, fmt.Errorf("list expenses: %w", err)
	}
	return p, nil
}

// ByDay sums the expenses per date (for the finance module).
func (s *Service) ByDay(ctx context.Context, org domain.OrgID, from, to time.Time) ([]DayAmount, error) {
	return s.repo.ByDay(ctx, org, from, to)
}
