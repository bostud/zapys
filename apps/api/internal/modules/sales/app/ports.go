// Package app holds the sales use cases and the ports they need.
package app

import (
	"context"
	"errors"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/sales/domain"
)

// Repository stores sales. Every method is scoped to one organization:
// another organization's sale is domain.ErrNotFound.
type Repository interface {
	// Insert stores a new sale with its lines and returns it with its id.
	Insert(ctx context.Context, org domain.OrgID, s domain.Sale) (domain.Sale, error)
	Get(ctx context.Context, org domain.OrgID, id domain.ID) (domain.Sale, error)
	// Lock is Get that locks the sale until the caller's transaction ends.
	Lock(ctx context.Context, org domain.OrgID, id domain.ID) (domain.Sale, error)
	// SetCancelled stores the sale's cancellation.
	SetCancelled(ctx context.Context, org domain.OrgID, id domain.ID, at time.Time) error
	// List returns the sales sold in the range (and of the person, if set),
	// newest first, with their lines.
	List(ctx context.Context, org domain.OrgID, q Query) ([]domain.Sale, error)
	// PeopleActivity counts each person's completed sales and finds the latest.
	PeopleActivity(ctx context.Context, org domain.OrgID, personIDs []string) (map[string]PersonActivity, error)
	// ItemStats sums each item's completed sales in the range, and finds when
	// it was last sold ever.
	ItemStats(ctx context.Context, org domain.OrgID, itemIDs []string, r Range) (map[string]ItemStats, error)
	// Profit sums the profit of the completed sales sold in the range.
	Profit(ctx context.Context, org domain.OrgID, r Range) (int64, error)
	// IncomeByDay sums the final prices of the completed sales sold in the
	// range per date in loc; days without any are absent.
	IncomeByDay(ctx context.Context, org domain.OrgID, r Range, loc *time.Location) ([]DayAmount, error)
	// LatestIncome returns up to limit completed sales with a final price
	// above zero, latest first and then by id downwards, and their total count.
	LatestIncome(ctx context.Context, org domain.OrgID, r Range, limit int) ([]IncomeSale, int, error)
}

// DayAmount is a date's sum in minor units; Day is midnight UTC.
type DayAmount struct {
	Day    time.Time
	Amount int64
}

// IncomeSale is a completed sale as income of the organization.
type IncomeSale struct {
	ID       domain.ID
	PersonID string
	At       time.Time
	Final    int64
	// PersonName is filled in by the use case.
	PersonName string
}

// Tx runs work in one transaction (the platform's TxManager).
type Tx interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}

// PersonState is what a sale may do with a person id.
type PersonState int

const (
	PersonMissing PersonState = iota
	PersonArchived
	PersonActive
)

// People is what sales need from the people module.
type People interface {
	State(ctx context.Context, org domain.OrgID, id string) (PersonState, error)
	// Names maps those ids that are people of the organization to their names.
	Names(ctx context.Context, org domain.OrgID, ids []string) (map[string]string, error)
}

// StockLine is a quantity of an item taken out of stock.
type StockLine struct {
	ItemID   string
	Quantity int64
}

// ErrItemUnavailable: an item was archived or deleted while the sale was
// being made.
var ErrItemUnavailable = errors.New("item unavailable")

// Storage is what sales need from the storage module.
type Storage interface {
	// ForSale maps those ids that are active items to what a sale takes.
	ForSale(ctx context.Context, org domain.OrgID, ids []string) (map[string]domain.Stock, error)
	// Deduct takes the lines out of stock in the caller's transaction: all
	// or none. It returns *domain.InsufficientStockError (item ids only) or
	// ErrItemUnavailable.
	Deduct(ctx context.Context, org domain.OrgID, saleID domain.ID, lines []StockLine) error
	// Return puts a sale's stock back; a second return changes nothing.
	Return(ctx context.Context, org domain.OrgID, saleID domain.ID) error
}

// Range is a half-open time interval [From, To).
type Range struct{ From, To time.Time }

// Query selects sales for the list.
type Query struct {
	Range    Range
	PersonID string
}

// PersonActivity is a person's completed sales.
type PersonActivity struct {
	Total int
	Last  *LastSale
}

// LastSale is a person's latest completed sale.
type LastSale struct {
	ID    domain.ID
	At    time.Time
	Final int64
}

// ItemStats are an item's completed sales in a range.
type ItemStats struct {
	// LastSoldAt is the latest completed sale ever, nil if none.
	LastSoldAt *time.Time
	Sold       int64
	Profit     int64
}
