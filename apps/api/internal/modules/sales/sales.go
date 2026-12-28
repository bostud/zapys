// Package sales is the public facade of the sales module (ADR-0003): sales
// of storage items to people. It checks people and takes stock through the
// People and Storage ports (adapters in bootstrap), and reports sales
// statistics back to the people and storage modules.
package sales

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	saleshttp "github.com/bostud/zapys/apps/api/internal/modules/sales/adapters/http"
	salespg "github.com/bostud/zapys/apps/api/internal/modules/sales/adapters/postgres"
	"github.com/bostud/zapys/apps/api/internal/modules/sales/app"
	"github.com/bostud/zapys/apps/api/internal/modules/sales/domain"
	platformpg "github.com/bostud/zapys/apps/api/internal/platform/postgres"
)

// PersonState is what a sale may do with a person id.
type PersonState = app.PersonState

const (
	PersonMissing  = app.PersonMissing
	PersonArchived = app.PersonArchived
	PersonActive   = app.PersonActive
)

// People is what sales need from the people module.
type People interface {
	State(ctx context.Context, orgID, id string) (PersonState, error)
	Names(ctx context.Context, orgID string, ids []string) (map[string]string, error)
}

// Stock is what a sale takes from an active item: amounts in minor units.
type Stock = domain.Stock

// Line is a sold quantity of an item.
type Line = app.StockLine

// ErrItemUnavailable: Deduct found an item archived or deleted.
var ErrItemUnavailable = app.ErrItemUnavailable

// ShortStockError names the items Deduct found short of stock.
type ShortStockError struct{ ItemIDs []string }

func (e *ShortStockError) Error() string { return "insufficient stock" }

// Storage is what sales need from the storage module. Deduct and Return
// run in the caller's transaction (platform/postgres.TxManager).
type Storage interface {
	ForSale(ctx context.Context, orgID string, ids []string) (map[string]Stock, error)
	// Deduct returns *ShortStockError or ErrItemUnavailable.
	Deduct(ctx context.Context, orgID, saleID string, lines []Line) error
	Return(ctx context.Context, orgID, saleID string) error
}

// PersonActivity is a person's completed sales; LastSale is their latest.
type (
	PersonActivity = app.PersonActivity
	LastSale       = app.LastSale
	ItemStats      = app.ItemStats
)

// Deps are the infrastructure handles and the ports the module needs.
type Deps struct {
	Postgres *pgxpool.Pool
	Log      *slog.Logger
	People   People
	Storage  Storage
}

// Module is the wired sales module.
type Module struct {
	svc *app.Service
	log *slog.Logger
}

func New(d Deps) *Module {
	svc := app.NewService(salespg.NewSales(d.Postgres), platformpg.NewTxManager(d.Postgres),
		people{d.People}, storage{d.Storage}, time.Now)
	return &Module{svc: svc, log: d.Log}
}

// RegisterHTTP mounts /api/sales; mount it behind RequireOrganization.
func (m *Module) RegisterHTTP(mux *http.ServeMux) {
	saleshttp.Register(mux, m.svc, m.log, time.Now)
}

// PeopleActivity maps those people with completed sales to their activity.
func (m *Module) PeopleActivity(ctx context.Context, orgID string, ids []string) (map[string]PersonActivity, error) {
	return m.svc.PeopleActivity(ctx, domain.OrgID(orgID), ids)
}

// ItemStats maps those items ever sold (completed sales) to their sales in
// [from, to) and when they were last sold.
func (m *Module) ItemStats(ctx context.Context, orgID string, ids []string, from, to time.Time) (map[string]ItemStats, error) {
	return m.svc.ItemStats(ctx, domain.OrgID(orgID), ids, app.Range{From: from, To: to})
}

// Profit is the profit of the completed sales in [from, to).
func (m *Module) Profit(ctx context.Context, orgID string, from, to time.Time) (int64, error) {
	return m.svc.Profit(ctx, domain.OrgID(orgID), app.Range{From: from, To: to})
}

// DayAmount is a date's sum in minor units; Day is midnight UTC.
type DayAmount = app.DayAmount

// IncomeSale is a completed paid sale with its buyer's name.
type IncomeSale = app.IncomeSale

// IncomeByDay sums the final prices of the completed sales in [from, to)
// per date in loc.
func (m *Module) IncomeByDay(ctx context.Context, orgID string, from, to time.Time, loc *time.Location) ([]DayAmount, error) {
	return m.svc.IncomeByDay(ctx, domain.OrgID(orgID), app.Range{From: from, To: to}, loc)
}

// LatestIncome returns up to limit completed paid sales in [from, to),
// latest first and then by id downwards, and how many there are in total.
func (m *Module) LatestIncome(ctx context.Context, orgID string, from, to time.Time, limit int) ([]IncomeSale, int, error) {
	return m.svc.LatestIncome(ctx, domain.OrgID(orgID), app.Range{From: from, To: to}, limit)
}

// people adapts the facade port to the app port.
type people struct{ p People }

func (a people) State(ctx context.Context, org domain.OrgID, id string) (app.PersonState, error) {
	return a.p.State(ctx, string(org), id)
}

func (a people) Names(ctx context.Context, org domain.OrgID, ids []string) (map[string]string, error) {
	return a.p.Names(ctx, string(org), ids)
}

// storage adapts the facade port to the app port.
type storage struct{ s Storage }

func (a storage) ForSale(ctx context.Context, org domain.OrgID, ids []string) (map[string]domain.Stock, error) {
	return a.s.ForSale(ctx, string(org), ids)
}

func (a storage) Deduct(ctx context.Context, org domain.OrgID, saleID domain.ID, lines []app.StockLine) error {
	err := a.s.Deduct(ctx, string(org), string(saleID), lines)
	var short *ShortStockError
	if errors.As(err, &short) {
		out := &domain.InsufficientStockError{Items: make([]domain.Shortage, len(short.ItemIDs))}
		for i, id := range short.ItemIDs {
			out.Items[i] = domain.Shortage{ItemID: id}
		}
		return out
	}
	return err
}

func (a storage) Return(ctx context.Context, org domain.OrgID, saleID domain.ID) error {
	return a.s.Return(ctx, string(org), string(saleID))
}
