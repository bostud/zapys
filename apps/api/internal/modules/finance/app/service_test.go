package app_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/finance/app"
	"github.com/bostud/zapys/apps/api/internal/modules/finance/domain"
)

var (
	ctx     = context.Background()
	kyiv, _ = time.LoadLocation("Europe/Kyiv")
)

func date(m time.Month, d int) time.Time { return time.Date(2026, m, d, 0, 0, 0, 0, time.UTC) }

// source is a fake income source over operations sorted latest first.
type source struct {
	ops   []domain.Operation
	days  []domain.DayAmount
	asked app.Span
	err   error
}

func (s *source) ByDay(_ context.Context, _ string, span app.Span, _ *time.Location) ([]domain.DayAmount, error) {
	s.asked = span
	return s.days, s.err
}

func (s *source) Latest(_ context.Context, _ string, span app.Span, limit int) ([]domain.Operation, int, error) {
	s.asked = span
	return s.ops[:min(limit, len(s.ops))], len(s.ops), s.err
}

type expenses []domain.DayAmount

func (e expenses) ByDay(context.Context, string, time.Time, time.Time) ([]domain.DayAmount, error) {
	return e, nil
}

func ops(kind domain.Kind, n int) []domain.Operation {
	out := make([]domain.Operation, n)
	for i := range out {
		// Pairs share a moment, within a source and across sources.
		out[i] = domain.Operation{Kind: kind, ID: fmt.Sprintf("%s-%02d", kind, n-i), At: date(5, 20).Add(-time.Duration(i/2) * time.Hour), Amount: 1}
	}
	return out
}

func TestSummary(t *testing.T) {
	visits := &source{days: []domain.DayAmount{{Day: date(5, 14), Amount: 50000}}}
	sales := &source{days: []domain.DayAmount{{Day: date(5, 14), Amount: 49500}}}
	s := app.NewService([]app.IncomeSource{visits, sales}, expenses{{Day: date(5, 14), Amount: 10}})
	got, err := s.Summary(ctx, "a", domain.Range{From: date(5, 14), To: date(5, 14)}, kyiv)
	if err != nil || got.Income != 99500 || got.Expense != 10 {
		t.Fatalf("summary = %+v %v", got, err)
	}
	// The last day is included, in the organization's zone.
	if !sales.asked.From.Equal(time.Date(2026, 5, 14, 0, 0, 0, 0, kyiv)) || !sales.asked.To.Equal(time.Date(2026, 5, 15, 0, 0, 0, 0, kyiv)) {
		t.Fatalf("asked = %+v", sales.asked)
	}
}

func TestIncome_PagesNeverRepeat(t *testing.T) {
	s := app.NewService([]app.IncomeSource{&source{ops: ops(domain.Visit, 7)}, &source{ops: ops(domain.Sale, 6)}}, nil)
	r := domain.Range{From: date(5, 1), To: date(5, 31)}
	seen := map[string]bool{}
	var last time.Time
	for page := 0; page < 5; page++ {
		got, err := s.Income(ctx, "a", r, kyiv, 3, page*3)
		if err != nil || got.Total != 13 {
			t.Fatalf("page %d = %+v %v", page, got, err)
		}
		if want := min(3, 13-page*3); len(got.Items) != want {
			t.Fatalf("page %d has %d items, want %d", page, len(got.Items), want)
		}
		for _, o := range got.Items {
			if seen[o.ID] || (!last.IsZero() && o.At.After(last)) {
				t.Fatalf("page %d: %s repeated or out of order", page, o.ID)
			}
			seen[o.ID], last = true, o.At
		}
	}
	if len(seen) != 13 {
		t.Fatalf("saw %d operations", len(seen))
	}
	if got, err := s.Income(ctx, "a", r, kyiv, 3, 300); err != nil || got.Total != 13 || len(got.Items) != 0 {
		t.Fatalf("beyond the end = %+v %v", got, err)
	}
}

func TestErrors(t *testing.T) {
	broken := errors.New("broken")
	s := app.NewService([]app.IncomeSource{&source{err: broken}}, expenses(nil))
	r := domain.Range{From: date(5, 1), To: date(5, 31)}
	if _, err := s.Summary(ctx, "a", r, kyiv); !errors.Is(err, broken) {
		t.Errorf("summary = %v", err)
	}
	if _, err := s.Income(ctx, "a", r, kyiv, 20, 0); !errors.Is(err, broken) {
		t.Errorf("income = %v", err)
	}
	bad := domain.Range{From: date(5, 2), To: date(5, 1)}
	var ve *domain.ValidationError
	if _, err := s.Summary(ctx, "a", bad, kyiv); !errors.As(err, &ve) {
		t.Errorf("bad range summary = %v", err)
	}
	if _, err := s.Income(ctx, "a", bad, kyiv, 20, 0); !errors.As(err, &ve) {
		t.Errorf("bad range income = %v", err)
	}
}
