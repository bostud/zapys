// Package apptest has in-memory fakes of the sales ports for tests.
package apptest

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/sales/app"
	"github.com/bostud/zapys/apps/api/internal/modules/sales/domain"
)

// Snapshotter can save its state and give back a function restoring it.
type Snapshotter interface{ Snapshot() (restore func()) }

// Tx is a fake transaction over in-memory fakes: an error restores them.
type Tx struct{ Parts []Snapshotter }

func (t Tx) WithinTx(ctx context.Context, fn func(ctx context.Context) error) error {
	restores := make([]func(), len(t.Parts))
	for i, p := range t.Parts {
		restores[i] = p.Snapshot()
	}
	if err := fn(ctx); err != nil {
		for _, r := range restores {
			r()
		}
		return err
	}
	return nil
}

// MemRepo is an in-memory app.Repository.
type MemRepo struct {
	mu    sync.Mutex
	sales []domain.Sale
	seq   int
}

func (r *MemRepo) Snapshot() func() {
	r.mu.Lock()
	defer r.mu.Unlock()
	saved := slices.Clone(r.sales)
	return func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.sales = saved
	}
}

// All returns every stored sale, oldest first.
func (r *MemRepo) All() []domain.Sale {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.sales)
}

func (r *MemRepo) Insert(_ context.Context, org domain.OrgID, s domain.Sale) (domain.Sale, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seq++
	s.ID, s.Org, s.CreatedAt = domain.ID(fmt.Sprintf("00000000-0000-4000-8000-%012d", r.seq)), org, s.SoldAt
	s.Lines = slices.Clone(s.Lines)
	r.sales = append(r.sales, s)
	return s, nil
}

func (r *MemRepo) Get(_ context.Context, org domain.OrgID, id domain.ID) (domain.Sale, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, s := range r.sales {
		if s.Org == org && s.ID == id {
			return s, nil
		}
	}
	return domain.Sale{}, domain.ErrNotFound
}

func (r *MemRepo) Lock(ctx context.Context, org domain.OrgID, id domain.ID) (domain.Sale, error) {
	return r.Get(ctx, org, id)
}

func (r *MemRepo) SetCancelled(_ context.Context, org domain.OrgID, id domain.ID, at time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i, s := range r.sales {
		if s.Org == org && s.ID == id {
			r.sales[i].Status, r.sales[i].CancelledAt = domain.Cancelled, &at
			return nil
		}
	}
	return domain.ErrNotFound
}

func (r *MemRepo) List(_ context.Context, org domain.OrgID, q app.Query) ([]domain.Sale, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []domain.Sale
	for _, s := range r.sales {
		if s.Org == org && in(q.Range, s.SoldAt) && (q.PersonID == "" || s.PersonID == q.PersonID) {
			out = append(out, s)
		}
	}
	slices.SortStableFunc(out, func(a, b domain.Sale) int { return b.SoldAt.Compare(a.SoldAt) })
	return out, nil
}

func in(r app.Range, t time.Time) bool { return !t.Before(r.From) && t.Before(r.To) }

func (r *MemRepo) completed(org domain.OrgID) []domain.Sale {
	var out []domain.Sale
	for _, s := range r.sales {
		if s.Org == org && s.Status == domain.Completed {
			out = append(out, s)
		}
	}
	return out
}

func (r *MemRepo) PeopleActivity(_ context.Context, org domain.OrgID, ids []string) (map[string]app.PersonActivity, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[string]app.PersonActivity{}
	for _, s := range r.completed(org) {
		if !slices.Contains(ids, s.PersonID) {
			continue
		}
		a := out[s.PersonID]
		a.Total++
		if a.Last == nil || s.SoldAt.After(a.Last.At) {
			a.Last = &app.LastSale{ID: s.ID, At: s.SoldAt, Final: s.Final}
		}
		out[s.PersonID] = a
	}
	return out, nil
}

func (r *MemRepo) ItemStats(_ context.Context, org domain.OrgID, ids []string, rng app.Range) (map[string]app.ItemStats, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[string]app.ItemStats{}
	for _, s := range r.completed(org) {
		for _, l := range s.Lines {
			if !slices.Contains(ids, l.ItemID) {
				continue
			}
			st := out[l.ItemID]
			if st.LastSoldAt == nil || s.SoldAt.After(*st.LastSoldAt) {
				at := s.SoldAt
				st.LastSoldAt = &at
			}
			if in(rng, s.SoldAt) {
				st.Sold += l.Quantity
				st.Profit += l.Profit()
			}
			out[l.ItemID] = st
		}
	}
	return out, nil
}

func (r *MemRepo) Profit(_ context.Context, org domain.OrgID, rng app.Range) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var sum int64
	for _, s := range r.completed(org) {
		if in(rng, s.SoldAt) {
			sum += s.Profit()
		}
	}
	return sum, nil
}

func (r *MemRepo) IncomeByDay(context.Context, domain.OrgID, app.Range, *time.Location) ([]app.DayAmount, error) {
	return nil, nil
}

func (r *MemRepo) LatestIncome(context.Context, domain.OrgID, app.Range, int) ([]app.IncomeSale, int, error) {
	return nil, 0, nil
}

// People is a fake app.People: names of people and their state.
type People struct {
	ByID     map[string]string
	Archived map[string]bool
}

func (p People) State(_ context.Context, _ domain.OrgID, id string) (app.PersonState, error) {
	switch {
	case p.Archived[id]:
		return app.PersonArchived, nil
	case p.ByID[id] != "":
		return app.PersonActive, nil
	}
	return app.PersonMissing, nil
}

func (p People) Names(_ context.Context, _ domain.OrgID, ids []string) (map[string]string, error) {
	out := map[string]string{}
	for _, id := range ids {
		if n, ok := p.ByID[id]; ok {
			out[id] = n
		}
	}
	return out, nil
}

// Storage is a fake app.Storage over active items by id.
type Storage struct {
	mu       sync.Mutex
	Items    map[string]domain.Stock
	Returned map[domain.ID]int
	sold     map[domain.ID][]app.StockLine
	// Unavailable makes Deduct fail as if the item was archived meanwhile.
	Unavailable bool
}

func (s *Storage) Snapshot() func() {
	s.mu.Lock()
	defer s.mu.Unlock()
	items, sold := maps.Clone(s.Items), maps.Clone(s.sold)
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.Items, s.sold = items, sold
	}
}

// Quantity is an item's stock.
func (s *Storage) Quantity(id string) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Items[id].Quantity
}

func (s *Storage) ForSale(_ context.Context, _ domain.OrgID, ids []string) (map[string]domain.Stock, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]domain.Stock{}
	for _, id := range ids {
		if it, ok := s.Items[id]; ok {
			out[id] = it
		}
	}
	return out, nil
}

func (s *Storage) Deduct(_ context.Context, _ domain.OrgID, saleID domain.ID, lines []app.StockLine) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Unavailable {
		return app.ErrItemUnavailable
	}
	short := &domain.InsufficientStockError{}
	for _, l := range lines {
		if s.Items[l.ItemID].Quantity < l.Quantity {
			short.Items = append(short.Items, domain.Shortage{ItemID: l.ItemID})
		}
	}
	if len(short.Items) > 0 {
		return short
	}
	s.Items = maps.Clone(s.Items)
	for _, l := range lines {
		it := s.Items[l.ItemID]
		it.Quantity -= l.Quantity
		s.Items[l.ItemID] = it
	}
	if s.sold == nil {
		s.sold = map[domain.ID][]app.StockLine{}
	} else {
		s.sold = maps.Clone(s.sold)
	}
	s.sold[saleID] = lines
	return nil
}

func (s *Storage) Return(_ context.Context, _ domain.OrgID, saleID domain.ID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Returned == nil {
		s.Returned = map[domain.ID]int{}
	}
	s.Returned[saleID]++
	if s.Returned[saleID] > 1 {
		return nil
	}
	s.Items = maps.Clone(s.Items)
	for _, l := range s.sold[saleID] {
		it := s.Items[l.ItemID]
		it.Quantity += l.Quantity
		s.Items[l.ItemID] = it
	}
	return nil
}
