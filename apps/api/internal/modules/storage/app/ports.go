// Package app holds the storage use cases and the ports they need.
package app

import (
	"context"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/storage/domain"
)

// Repository stores items and their movements.
type Repository interface {
	// Insert stores a new item with no stock; a used name key returns a
	// *domain.NameTakenError.
	Insert(ctx context.Context, org domain.OrgID, d domain.Details) (domain.Item, error)
	// Get returns domain.ErrNotFound if the id is not an item of the org.
	Get(ctx context.Context, org domain.OrgID, id domain.ID) (domain.Item, error)
	// Lock is Get that locks the item until the caller's transaction ends.
	Lock(ctx context.Context, org domain.OrgID, id domain.ID) (domain.Item, error)
	// Save writes the details and the archive mark (ErrNotFound,
	// *NameTakenError); stock changes only through Move.
	Save(ctx context.Context, item domain.Item) (domain.Item, error)
	// Move stores the movement with the item's new quantity, received total
	// and buy price, returning the stored item.
	Move(ctx context.Context, item domain.Item, m domain.Movement) (domain.Item, error)
	// List returns the org's items matching the filter, by name.
	List(ctx context.Context, org domain.OrgID, f Filter) ([]domain.Item, error)
	// Totals sums the values of the org's active items.
	Totals(ctx context.Context, org domain.OrgID) (domain.Values, error)
	// Movements returns an item's movements, newest first.
	Movements(ctx context.Context, org domain.OrgID, id domain.ID) ([]domain.Movement, error)
	// ByIDs returns those ids that are items of the org, in any order.
	ByIDs(ctx context.Context, org domain.OrgID, ids []domain.ID) ([]domain.Item, error)
	// LockMany is ByIDs that locks the items in id order (no deadlocks
	// between concurrent sales) until the caller's transaction ends.
	LockMany(ctx context.Context, org domain.OrgID, ids []domain.ID) ([]domain.Item, error)
	// SaleMovements returns the movements of a sale, oldest first.
	SaleMovements(ctx context.Context, org domain.OrgID, saleID string) ([]domain.Movement, error)
}

// Tx runs work in one transaction (the platform's TxManager).
type Tx interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}

// Stock selects items of the list.
type Stock string

const (
	// AllActive is every active item, the default.
	AllActive  Stock = "all"
	InStock    Stock = "in_stock"
	OutOfStock Stock = "out_of_stock"
	Archived   Stock = "archived"
)

// ParseStock returns the filter, or false for an unknown value.
func ParseStock(s string) (Stock, bool) {
	switch Stock(s) {
	case "", AllActive:
		return AllActive, true
	case InStock, OutOfStock, Archived:
		return Stock(s), true
	}
	return "", false
}

// Filter selects items: a name search and a stock filter.
type Filter struct {
	Search string
	Stock  Stock
}

// Range is a half-open time interval [From, To).
type Range struct{ From, To time.Time }

// SalesStats are an item's sales in a range, and when it was last sold ever.
type SalesStats struct {
	LastSoldAt *time.Time
	Sold       int64
	// Profit in minor units: sale prices minus their cost.
	Profit int64
}

// SalesSource provides sales of items (the sales module, wired in
// bootstrap). Missing ids mean no sales.
type SalesSource interface {
	ForItems(ctx context.Context, org domain.OrgID, ids []domain.ID, r Range) (map[domain.ID]SalesStats, error)
	// Total is the profit of all sales in the range.
	Total(ctx context.Context, org domain.OrgID, r Range) (int64, error)
}

// NoSales is the SalesSource until sales exist.
type NoSales struct{}

func (NoSales) ForItems(context.Context, domain.OrgID, []domain.ID, Range) (map[domain.ID]SalesStats, error) {
	return nil, nil
}

func (NoSales) Total(context.Context, domain.OrgID, Range) (int64, error) { return 0, nil }
