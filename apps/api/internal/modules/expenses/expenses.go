// Package expenses is the public facade of the expenses module (ADR-0003):
// what the organization spent, when and on what. The finance module reads
// its sums per day (wired in bootstrap).
package expenses

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	expenseshttp "github.com/bostud/zapys/apps/api/internal/modules/expenses/adapters/http"
	expensespg "github.com/bostud/zapys/apps/api/internal/modules/expenses/adapters/postgres"
	"github.com/bostud/zapys/apps/api/internal/modules/expenses/app"
	"github.com/bostud/zapys/apps/api/internal/modules/expenses/domain"
)

// DayAmount is a date's expenses in minor units; Day is midnight UTC.
type DayAmount = app.DayAmount

// Deps are the infrastructure handles the module needs.
type Deps struct {
	Postgres *pgxpool.Pool
	Log      *slog.Logger
}

// Module is the wired expenses module.
type Module struct {
	svc *app.Service
	log *slog.Logger
}

func New(d Deps) *Module {
	return &Module{svc: app.NewService(expensespg.NewExpenses(d.Postgres), time.Now), log: d.Log}
}

// RegisterHTTP mounts /api/expenses; mount it behind RequireOrganization.
func (m *Module) RegisterHTTP(mux *http.ServeMux) { expenseshttp.Register(mux, m.svc, m.log) }

// ByDay sums the expenses of each date in [from, to] that has any.
func (m *Module) ByDay(ctx context.Context, orgID string, from, to time.Time) ([]DayAmount, error) {
	return m.svc.ByDay(ctx, domain.OrgID(orgID), from, to)
}
