// Package storage is the public facade of the storage module (ADR-0003).
// Sales take items through it (ForSale), deduct and return stock in their
// own transaction (Deduct, Return), and feed back sales statistics through
// SalesSource (wired in bootstrap).
package storage

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	storagehttp "github.com/bostud/zapys/apps/api/internal/modules/storage/adapters/http"
	storagepg "github.com/bostud/zapys/apps/api/internal/modules/storage/adapters/postgres"
	"github.com/bostud/zapys/apps/api/internal/modules/storage/app"
	"github.com/bostud/zapys/apps/api/internal/modules/storage/domain"
	platformpg "github.com/bostud/zapys/apps/api/internal/platform/postgres"
)

var (
	// ErrNotFound: no such item in the organization.
	ErrNotFound = domain.ErrNotFound
	// ErrArchived: the item exists but is not offered for sale.
	ErrArchived = domain.ErrArchived
	// ErrInsufficientStock matches every *InsufficientStockError.
	ErrInsufficientStock = domain.ErrInsufficientStock
)

// InsufficientStockError names the items a sale wants more of than there is.
type InsufficientStockError struct{ ItemIDs []string }

func (e *InsufficientStockError) Error() string        { return ErrInsufficientStock.Error() }
func (e *InsufficientStockError) Is(target error) bool { return target == ErrInsufficientStock }

// Range is a half-open time interval [From, To).
type Range = app.Range

// SalesStats are an item's sales in a range, and when it was last sold ever.
type SalesStats = app.SalesStats

// SalesSource provides sales statistics by item id; missing ids mean none.
type SalesSource interface {
	ForItems(ctx context.Context, orgID string, ids []string, r Range) (map[string]SalesStats, error)
	Total(ctx context.Context, orgID string, r Range) (int64, error)
}

// SaleItem is what a sale takes from an item: amounts in minor units.
type SaleItem struct {
	ID, Name, Unit string
	SellPrice      int64
	// BuyPrice is the cost of one unit at the time of the sale.
	BuyPrice int64
	Quantity int64
}

// Line is a sold quantity of an item.
type Line struct {
	ItemID   string
	Quantity int64
}

// Deps are the infrastructure handles the module needs.
type Deps struct {
	Postgres *pgxpool.Pool
	Log      *slog.Logger
}

// Module is the wired storage module.
type Module struct {
	svc *app.Service
	log *slog.Logger
}

// New wires the module with no sales; SetSalesSource plugs them in.
func New(d Deps) *Module {
	svc := app.NewService(storagepg.NewItems(d.Postgres), platformpg.NewTxManager(d.Postgres), time.Now)
	return &Module{svc: svc, log: d.Log}
}

// RegisterHTTP mounts /api/storage; mount it behind RequireOrganization.
func (m *Module) RegisterHTTP(mux *http.ServeMux) {
	storagehttp.Register(mux, m.svc, m.log, time.Now)
}

// SetSalesSource replaces where sales statistics come from.
func (m *Module) SetSalesSource(src SalesSource) { m.svc.SetSalesSource(salesAdapter{src}) }

// ForSale maps those ids that are active items of the organization to what
// a sale needs from them.
func (m *Module) ForSale(ctx context.Context, orgID string, ids []string) (map[string]SaleItem, error) {
	items, err := m.svc.ForSale(ctx, domain.OrgID(orgID), toIDs(ids))
	if err != nil {
		return nil, err
	}
	out := make(map[string]SaleItem, len(items))
	for _, it := range items {
		out[string(it.ID)] = SaleItem{
			ID: string(it.ID), Name: it.Name, Unit: it.Unit,
			SellPrice: it.SellPrice, BuyPrice: it.BuyPrice, Quantity: it.Quantity,
		}
	}
	return out, nil
}

// Deduct takes a sale's lines out of stock, in the caller's transaction when
// ctx carries one (platform/postgres.TxManager): all lines or none. It
// returns *InsufficientStockError, ErrNotFound or ErrArchived.
func (m *Module) Deduct(ctx context.Context, orgID, saleID string, lines []Line) error {
	ls := make([]app.Line, len(lines))
	for i, l := range lines {
		ls[i] = app.Line{ItemID: domain.ID(l.ItemID), Quantity: l.Quantity}
	}
	err := m.svc.Deduct(ctx, domain.OrgID(orgID), saleID, ls)
	var short *domain.InsufficientStockError
	if errors.As(err, &short) {
		ids := make([]string, len(short.ItemIDs))
		for i, id := range short.ItemIDs {
			ids[i] = string(id)
		}
		return &InsufficientStockError{ItemIDs: ids}
	}
	return err
}

// Return puts a cancelled sale's stock back, in the caller's transaction
// when ctx carries one. Returning a sale twice changes nothing.
func (m *Module) Return(ctx context.Context, orgID, saleID string) error {
	return m.svc.Return(ctx, domain.OrgID(orgID), saleID)
}

func toIDs(ids []string) []domain.ID {
	out := make([]domain.ID, len(ids))
	for i, id := range ids {
		out[i] = domain.ID(id)
	}
	return out
}

// salesAdapter turns the string-keyed facade port into the app port.
type salesAdapter struct{ src SalesSource }

func (a salesAdapter) ForItems(ctx context.Context, org domain.OrgID, ids []domain.ID, r app.Range) (map[domain.ID]app.SalesStats, error) {
	strs := make([]string, len(ids))
	for i, id := range ids {
		strs[i] = string(id)
	}
	got, err := a.src.ForItems(ctx, string(org), strs, r)
	if err != nil {
		return nil, err
	}
	out := make(map[domain.ID]app.SalesStats, len(got))
	for id, s := range got {
		out[domain.ID(id)] = s
	}
	return out, nil
}

func (a salesAdapter) Total(ctx context.Context, org domain.OrgID, r app.Range) (int64, error) {
	return a.src.Total(ctx, string(org), r)
}
