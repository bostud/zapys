// Package apptest has test doubles for the storage use cases.
package apptest

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/storage/app"
	"github.com/bostud/zapys/apps/api/internal/modules/storage/domain"
)

// MemRepo is an in-memory app.Repository ordered by name, then id.
type MemRepo struct {
	mu        sync.Mutex
	seq       int
	items     map[domain.ID]domain.Item
	movements []domain.Movement
}

func NewMemRepo() *MemRepo { return &MemRepo{items: map[domain.ID]domain.Item{}} }

var _ app.Repository = (*MemRepo)(nil)

func (r *MemRepo) taken(org domain.OrgID, name string, except domain.ID) (domain.ID, bool) {
	for _, it := range r.items {
		if it.Org == org && it.ID != except && domain.NameKey(it.Name) == domain.NameKey(name) {
			return it.ID, true
		}
	}
	return "", false
}

func (r *MemRepo) Insert(_ context.Context, org domain.OrgID, d domain.Details) (domain.Item, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if id, ok := r.taken(org, d.Name, ""); ok {
		return domain.Item{}, &domain.NameTakenError{ID: id}
	}
	r.seq++
	now := time.Now()
	it := domain.Item{ID: domain.ID(fmt.Sprintf("i%d", r.seq)), Org: org, Details: d, CreatedAt: now, UpdatedAt: now}
	r.items[it.ID] = it
	return it, nil
}

func (r *MemRepo) Get(_ context.Context, org domain.OrgID, id domain.ID) (domain.Item, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	it, ok := r.items[id]
	if !ok || it.Org != org {
		return domain.Item{}, domain.ErrNotFound
	}
	return it, nil
}

func (r *MemRepo) Lock(ctx context.Context, org domain.OrgID, id domain.ID) (domain.Item, error) {
	return r.Get(ctx, org, id)
}

func (r *MemRepo) Save(_ context.Context, item domain.Item) (domain.Item, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	old, ok := r.items[item.ID]
	if !ok || old.Org != item.Org {
		return domain.Item{}, domain.ErrNotFound
	}
	if id, taken := r.taken(item.Org, item.Name, item.ID); taken {
		return domain.Item{}, &domain.NameTakenError{ID: id}
	}
	old.Details, old.ArchivedAt, old.UpdatedAt = item.Details, item.ArchivedAt, time.Now()
	r.items[item.ID] = old
	return old, nil
}

func (r *MemRepo) Move(_ context.Context, item domain.Item, m domain.Movement) (domain.Item, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	old, ok := r.items[item.ID]
	if !ok || old.Org != item.Org {
		return domain.Item{}, domain.ErrNotFound
	}
	r.seq++
	m.ID = fmt.Sprintf("m%d", r.seq)
	m.ItemID = item.ID
	r.movements = append(r.movements, m)
	old.Quantity, old.ReceivedTotal, old.BuyPrice = item.Quantity, item.ReceivedTotal, item.BuyPrice
	r.items[item.ID] = old
	return old, nil
}

func (r *MemRepo) matches(it domain.Item, f app.Filter) bool {
	if f.Search != "" && !strings.Contains(strings.ToLower(it.Name), strings.ToLower(f.Search)) {
		return false
	}
	switch f.Stock {
	case app.Archived:
		return it.Archived()
	case app.InStock:
		return !it.Archived() && it.Quantity > 0
	case app.OutOfStock:
		return !it.Archived() && it.Quantity == 0
	default:
		return !it.Archived()
	}
}

func (r *MemRepo) List(_ context.Context, org domain.OrgID, f app.Filter) ([]domain.Item, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []domain.Item
	for _, it := range r.items {
		if it.Org == org && r.matches(it, f) {
			out = append(out, it)
		}
	}
	slices.SortFunc(out, func(a, b domain.Item) int {
		if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
			return c
		}
		return strings.Compare(string(a.ID), string(b.ID))
	})
	return out, nil
}

func (r *MemRepo) Totals(_ context.Context, org domain.OrgID) (domain.Values, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var sum domain.Values
	for _, it := range r.items {
		if it.Org == org && !it.Archived() {
			sum = sum.Add(it.Values())
		}
	}
	return domain.Values{StockCost: sum.StockCost, StockValue: sum.StockValue, StockProfit: sum.StockProfit}, nil
}

func (r *MemRepo) Movements(_ context.Context, org domain.OrgID, id domain.ID) ([]domain.Movement, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []domain.Movement
	for i := len(r.movements) - 1; i >= 0; i-- {
		if m := r.movements[i]; m.ItemID == id && r.items[id].Org == org {
			out = append(out, m)
		}
	}
	return out, nil
}

func (r *MemRepo) ByIDs(_ context.Context, org domain.OrgID, ids []domain.ID) ([]domain.Item, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []domain.Item
	for _, id := range ids {
		if it, ok := r.items[id]; ok && it.Org == org {
			out = append(out, it)
		}
	}
	return out, nil
}

func (r *MemRepo) LockMany(ctx context.Context, org domain.OrgID, ids []domain.ID) ([]domain.Item, error) {
	items, err := r.ByIDs(ctx, org, ids)
	slices.SortFunc(items, func(a, b domain.Item) int { return strings.Compare(string(a.ID), string(b.ID)) })
	return items, err
}

func (r *MemRepo) SaleMovements(_ context.Context, org domain.OrgID, saleID string) ([]domain.Movement, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []domain.Movement
	for _, m := range r.movements {
		if m.SaleID == saleID && r.items[m.ItemID].Org == org {
			out = append(out, m)
		}
	}
	return out, nil
}

// NoTx runs work directly (MemRepo is not transactional).
type NoTx struct{}

func (NoTx) WithinTx(ctx context.Context, fn func(ctx context.Context) error) error { return fn(ctx) }

// Sales is a fake app.SalesSource keyed by item id.
type Sales struct {
	Stats  map[domain.ID]app.SalesStats
	Profit int64
	Asked  app.Range
}

func (s *Sales) ForItems(_ context.Context, _ domain.OrgID, _ []domain.ID, r app.Range) (map[domain.ID]app.SalesStats, error) {
	s.Asked = r
	return s.Stats, nil
}

func (s *Sales) Total(context.Context, domain.OrgID, app.Range) (int64, error) { return s.Profit, nil }
