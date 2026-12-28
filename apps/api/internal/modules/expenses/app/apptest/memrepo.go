// Package apptest has test doubles for the expenses use cases.
package apptest

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/expenses/app"
	"github.com/bostud/zapys/apps/api/internal/modules/expenses/domain"
)

// MemRepo is an in-memory app.Repository.
type MemRepo struct {
	mu   sync.Mutex
	seq  int
	list []domain.Expense
}

// NewMemRepo returns an empty repository.
func NewMemRepo() *MemRepo { return &MemRepo{} }

var _ app.Repository = (*MemRepo)(nil)

func (r *MemRepo) Insert(_ context.Context, org domain.OrgID, d domain.Details) (domain.Expense, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seq++
	e := domain.Expense{ID: domain.ID(fmt.Sprintf("e%03d", r.seq)), Org: org, Details: d}
	// Last added first, as the list orders expenses of one date.
	r.list = slices.Insert(r.list, 0, e)
	return e, nil
}

func (r *MemRepo) index(org domain.OrgID, id domain.ID) int {
	return slices.IndexFunc(r.list, func(e domain.Expense) bool { return e.Org == org && e.ID == id })
}

func (r *MemRepo) Get(_ context.Context, org domain.OrgID, id domain.ID) (domain.Expense, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	i := r.index(org, id)
	if i < 0 {
		return domain.Expense{}, domain.ErrNotFound
	}
	return r.list[i], nil
}

func (r *MemRepo) Save(_ context.Context, e domain.Expense) (domain.Expense, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	i := r.index(e.Org, e.ID)
	if i < 0 {
		return domain.Expense{}, domain.ErrNotFound
	}
	r.list[i] = e
	return e, nil
}

func (r *MemRepo) Delete(_ context.Context, org domain.OrgID, id domain.ID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	i := r.index(org, id)
	if i < 0 {
		return domain.ErrNotFound
	}
	r.list = slices.Delete(r.list, i, i+1)
	return nil
}

func (r *MemRepo) List(_ context.Context, org domain.OrgID, q app.Query) (app.Page, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var p app.Page
	var all []domain.Expense
	for _, e := range r.list {
		if e.Org == org && matches(q.Filter, e) {
			all = append(all, e)
			p.TotalAmount += e.Amount
		}
	}
	slices.SortStableFunc(all, func(a, b domain.Expense) int { return b.SpentOn.Compare(a.SpentOn) })
	p.Total = len(all)
	start := min(q.Offset, len(all))
	p.Items = all[start:min(start+q.Limit, len(all))]
	return p, nil
}

func matches(f domain.Filter, e domain.Expense) bool {
	return (f.From == nil || !e.SpentOn.Before(*f.From)) && (f.To == nil || !e.SpentOn.After(*f.To)) &&
		(f.Min == nil || e.Amount >= *f.Min) && (f.Max == nil || e.Amount <= *f.Max) &&
		strings.Contains(strings.ToLower(e.Purpose), strings.ToLower(strings.TrimSpace(f.Search)))
}

func (r *MemRepo) ByDay(context.Context, domain.OrgID, time.Time, time.Time) ([]app.DayAmount, error) {
	return nil, nil
}
