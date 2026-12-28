// Package app holds the finance use cases and the ports they read from. The
// module stores nothing: it adds up what other modules report.
package app

import (
	"context"
	"fmt"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/finance/domain"
)

// Span is a half-open time interval [From, To).
type Span struct{ From, To time.Time }

// IncomeSource is one kind of income, e.g. visits or sales. It counts only
// operations with an amount above zero.
type IncomeSource interface {
	// ByDay sums the operations of the span per date in loc.
	ByDay(ctx context.Context, orgID string, s Span, loc *time.Location) ([]domain.DayAmount, error)
	// Latest returns up to limit operations of the span, latest first and
	// then by id downwards, and how many there are in total.
	Latest(ctx context.Context, orgID string, s Span, limit int) ([]domain.Operation, int, error)
}

// ExpenseSource sums the expenses per date of [from, to].
type ExpenseSource interface {
	ByDay(ctx context.Context, orgID string, from, to time.Time) ([]domain.DayAmount, error)
}

// Service implements the finance use cases.
type Service struct {
	income   []IncomeSource
	expenses ExpenseSource
}

func NewService(income []IncomeSource, expenses ExpenseSource) *Service {
	return &Service{income: income, expenses: expenses}
}

// Summary is the range's chart and totals; loc is the organization's zone.
func (s *Service) Summary(ctx context.Context, orgID string, r domain.Range, loc *time.Location) (domain.Summary, error) {
	if err := r.Validate(); err != nil {
		return domain.Summary{}, err
	}
	var income []domain.DayAmount
	for _, src := range s.income {
		days, err := src.ByDay(ctx, orgID, spanOf(r, loc), loc)
		if err != nil {
			return domain.Summary{}, fmt.Errorf("income by day: %w", err)
		}
		income = append(income, days...)
	}
	expense, err := s.expenses.ByDay(ctx, orgID, r.From, r.To)
	if err != nil {
		return domain.Summary{}, fmt.Errorf("expenses by day: %w", err)
	}
	return domain.Summarize(r, income, expense), nil
}

// IncomePage is one page of income operations out of Total.
type IncomePage struct {
	Items []domain.Operation
	Total int
}

// Income returns a page of the range's income operations, latest first.
// Every source gives its first offset+limit operations: the page is among them.
func (s *Service) Income(ctx context.Context, orgID string, r domain.Range, loc *time.Location, limit, offset int) (IncomePage, error) {
	if err := r.Validate(); err != nil {
		return IncomePage{}, err
	}
	var p IncomePage
	lists := make([][]domain.Operation, len(s.income))
	for i, src := range s.income {
		ops, total, err := src.Latest(ctx, orgID, spanOf(r, loc), offset+limit)
		if err != nil {
			return IncomePage{}, fmt.Errorf("latest income: %w", err)
		}
		lists[i], p.Total = ops, p.Total+total
	}
	all := domain.MergeLatest(lists...)
	start := min(offset, len(all))
	p.Items = all[start:min(start+limit, len(all))]
	return p, nil
}

// spanOf is the range's dates as moments in loc.
func spanOf(r domain.Range, loc *time.Location) Span {
	midnight := func(d time.Time, days int) time.Time {
		return time.Date(d.Year(), d.Month(), d.Day()+days, 0, 0, 0, 0, loc)
	}
	return Span{From: midnight(r.From, 0), To: midnight(r.To, 1)}
}
