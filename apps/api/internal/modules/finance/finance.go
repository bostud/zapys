// Package finance is the public facade of the finance module (ADR-0003):
// the organization's income and expenses over a range of dates. It stores
// nothing and reads the other modules through its ports (adapters in
// bootstrap).
package finance

import (
	"log/slog"
	"net/http"

	financehttp "github.com/bostud/zapys/apps/api/internal/modules/finance/adapters/http"
	"github.com/bostud/zapys/apps/api/internal/modules/finance/app"
	"github.com/bostud/zapys/apps/api/internal/modules/finance/domain"
)

type (
	// IncomeSource is one kind of income, e.g. visits or sales.
	IncomeSource = app.IncomeSource
	// ExpenseSource sums the expenses per date.
	ExpenseSource = app.ExpenseSource
	// Span is a half-open time interval [From, To).
	Span = app.Span
	// DayAmount is a date's sum in minor units; Day is midnight UTC.
	DayAmount = domain.DayAmount
	// Operation is one income operation.
	Operation = domain.Operation
)

const (
	Visit = domain.Visit
	Sale  = domain.Sale
)

// Deps are the sources the module adds up.
type Deps struct {
	Log      *slog.Logger
	Income   []IncomeSource
	Expenses ExpenseSource
}

// Module is the wired finance module.
type Module struct {
	svc *app.Service
	log *slog.Logger
}

func New(d Deps) *Module { return &Module{svc: app.NewService(d.Income, d.Expenses), log: d.Log} }

// RegisterHTTP mounts /api/finance; mount it behind RequireOrganization.
func (m *Module) RegisterHTTP(mux *http.ServeMux) { financehttp.Register(mux, m.svc, m.log) }
