package postgres_test

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/expenses/adapters/postgres"
	"github.com/bostud/zapys/apps/api/internal/modules/expenses/app"
	"github.com/bostud/zapys/apps/api/internal/modules/expenses/domain"
	platformpg "github.com/bostud/zapys/apps/api/internal/platform/postgres"
	"github.com/bostud/zapys/apps/api/internal/testinfra"
	"github.com/bostud/zapys/apps/api/migrations"
)

var ctx = context.Background()

func day(m time.Month, d int) time.Time { return time.Date(2026, m, d, 0, 0, 0, 0, time.UTC) }

type env struct {
	repo *postgres.Expenses
	a, b domain.OrgID
}

func setup(t *testing.T) env {
	t.Helper()
	url, _ := testinfra.Postgres(t)
	if err := platformpg.Migrate(ctx, url, migrations.FS, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := platformpg.NewPool(ctx, url, 4)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	a, b := testinfra.TwoOrganizations(t)
	return env{repo: postgres.NewExpenses(pool), a: domain.OrgID(a.ID), b: domain.OrgID(b.ID)}
}

func (e env) add(t *testing.T, org domain.OrgID, on time.Time, amount int64, purpose string) domain.Expense {
	t.Helper()
	x, err := e.repo.Insert(ctx, org, domain.Details{SpentOn: on, Amount: amount, Purpose: purpose})
	if err != nil {
		t.Fatal(err)
	}
	return x
}

func (e env) list(t *testing.T, q app.Query) app.Page {
	t.Helper()
	if q.Limit == 0 {
		q.Limit = 100
	}
	p, err := e.repo.List(ctx, e.a, q)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func purposes(p app.Page) []string {
	out := []string{}
	for _, x := range p.Items {
		out = append(out, x.Purpose)
	}
	return out
}

func ptr[T any](v T) *T { return &v }

func TestCRUD(t *testing.T) {
	e := setup(t)
	x := e.add(t, e.a, day(5, 10), 125050, "Оренда кабінету")
	got, err := e.repo.Get(ctx, e.a, x.ID)
	if err != nil || !got.SpentOn.Equal(day(5, 10)) || got.Amount != 125050 || got.Purpose != "Оренда кабінету" || got.Org != e.a {
		t.Fatalf("get = %+v %v", got, err)
	}
	got.SpentOn, got.Amount, got.Purpose = day(5, 11), 1, "Інше"
	saved, err := e.repo.Save(ctx, got)
	if err != nil || !saved.SpentOn.Equal(day(5, 11)) || saved.Amount != 1 || saved.Purpose != "Інше" {
		t.Fatalf("save = %+v %v", saved, err)
	}
	// Another organization sees nothing; unknown and malformed ids are not found.
	for _, id := range []domain.ID{x.ID, "not-a-uuid", domain.ID(testinfra.NewUUID())} {
		if _, err := e.repo.Get(ctx, e.b, id); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("get %s = %v", id, err)
		}
		if err := e.repo.Delete(ctx, e.b, id); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("delete %s = %v", id, err)
		}
		if _, err := e.repo.Save(ctx, domain.Expense{ID: id, Org: e.b, Details: got.Details}); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("save %s = %v", id, err)
		}
	}
	if err := e.repo.Delete(ctx, e.a, x.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.repo.Get(ctx, e.a, x.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("get deleted = %v", err)
	}
}

func TestList_OrderAndPages(t *testing.T) {
	e := setup(t)
	e.add(t, e.a, day(5, 10), 100, "10")
	e.add(t, e.a, day(5, 12), 200, "12 перша")
	e.add(t, e.a, day(5, 11), 300, "11")
	e.add(t, e.a, day(5, 12), 400, "12 друга")
	e.add(t, e.b, day(5, 12), 999, "чужа")

	all := e.list(t, app.Query{})
	if want := []string{"12 друга", "12 перша", "11", "10"}; !slices.Equal(purposes(all), want) {
		t.Fatalf("order = %v", purposes(all))
	}
	p := e.list(t, app.Query{Limit: 3, Offset: 3})
	if !slices.Equal(purposes(p), []string{"10"}) || p.Total != 4 || p.TotalAmount != 1000 {
		t.Fatalf("second page = %+v", p)
	}
	if p := e.list(t, app.Query{Limit: 3, Offset: 30}); len(p.Items) != 0 || p.Total != 4 {
		t.Fatalf("beyond the end = %+v", p)
	}
}

func TestList_Filters(t *testing.T) {
	e := setup(t)
	e.add(t, e.a, day(5, 9), 9999, "Оренда кабінету")
	e.add(t, e.a, day(5, 10), 10000, "Реклама")
	e.add(t, e.a, day(5, 12), 50000, "Доплата за оренду")
	e.add(t, e.a, day(5, 13), 50001, "Знижка 10%")
	e.add(t, e.a, day(5, 14), 60000, "Фарба 100 мл")
	e.add(t, e.a, day(5, 15), 70000, "a_b")

	cases := []struct {
		name string
		f    domain.Filter
		want []string
	}{
		{"dates, both inclusive", domain.Filter{From: ptr(day(5, 10)), To: ptr(day(5, 12))}, []string{"Доплата за оренду", "Реклама"}},
		{"only from", domain.Filter{From: ptr(day(5, 14))}, []string{"a_b", "Фарба 100 мл"}},
		{"only to", domain.Filter{To: ptr(day(5, 9))}, []string{"Оренда кабінету"}},
		{"amounts, both inclusive", domain.Filter{Min: ptr(int64(10000)), Max: ptr(int64(50000))}, []string{"Доплата за оренду", "Реклама"}},
		{"case-insensitive part", domain.Filter{Search: " ОРЕНД "}, []string{"Доплата за оренду", "Оренда кабінету"}},
		{"percent is literal", domain.Filter{Search: "10%"}, []string{"Знижка 10%"}},
		{"underscore is literal", domain.Filter{Search: "_"}, []string{"a_b"}},
		{"backslash is literal", domain.Filter{Search: `\`}, []string{}},
		{"all together", domain.Filter{From: ptr(day(5, 1)), To: ptr(day(5, 31)), Min: ptr(int64(10000)), Search: "оренд"}, []string{"Доплата за оренду"}},
	}
	for _, tc := range cases {
		p := e.list(t, app.Query{Filter: tc.f})
		var sum int64
		for _, x := range p.Items {
			sum += x.Amount
		}
		if !slices.Equal(purposes(p), tc.want) || p.Total != len(tc.want) || p.TotalAmount != sum {
			t.Errorf("%s: %v total %d sum %d", tc.name, purposes(p), p.Total, p.TotalAmount)
		}
	}
}

func TestByDay(t *testing.T) {
	e := setup(t)
	e.add(t, e.a, day(4, 30), 1, "поза межами")
	e.add(t, e.a, day(5, 1), 100, "a")
	e.add(t, e.a, day(5, 1), 200, "b")
	e.add(t, e.a, day(5, 31), 400, "c")
	e.add(t, e.a, day(6, 1), 1, "поза межами")
	e.add(t, e.b, day(5, 1), 999, "чужа")
	got, err := e.repo.ByDay(ctx, e.a, day(5, 1), day(5, 31))
	if err != nil || len(got) != 2 {
		t.Fatalf("by day = %+v %v", got, err)
	}
	if !got[0].Day.Equal(day(5, 1)) || got[0].Amount != 300 || !got[1].Day.Equal(day(5, 31)) || got[1].Amount != 400 {
		t.Fatalf("by day = %+v", got)
	}
}
