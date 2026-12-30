package postgres_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bostud/zapys/apps/api/internal/modules/sales/adapters/postgres"
	"github.com/bostud/zapys/apps/api/internal/modules/sales/app"
	"github.com/bostud/zapys/apps/api/internal/modules/sales/domain"
	platformpg "github.com/bostud/zapys/apps/api/internal/platform/postgres"
	"github.com/bostud/zapys/apps/api/internal/testinfra"
	"github.com/bostud/zapys/apps/api/migrations"
)

var ctx = context.Background()

type env struct {
	repo *postgres.Sales
	pool *pgxpool.Pool
	a, b domain.OrgID
	// cream and oil are item ids; olena and iryna person ids.
	cream, oil, olena, iryna string
}

func setup(t *testing.T) env {
	t.Helper()
	url, _ := testinfra.Postgres(t)
	if err := platformpg.Migrate(ctx, url, migrations.FS, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := platformpg.NewPool(ctx, url, 10)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	a, b := testinfra.TwoOrganizations(t)
	return env{
		repo: postgres.NewSales(pool), pool: pool, a: domain.OrgID(a.ID), b: domain.OrgID(b.ID),
		cream: testinfra.NewUUID(), oil: testinfra.NewUUID(), olena: testinfra.NewUUID(), iryna: testinfra.NewUUID(),
	}
}

var may10 = time.Date(2026, 5, 10, 9, 0, 0, 0, time.UTC)

// sell stores the spec's example sale: 2 creams and 1 oil, 10 % off.
func (e env) sell(t *testing.T, org domain.OrgID, person string, at time.Time) domain.Sale {
	t.Helper()
	items := map[string]domain.Stock{
		e.cream: {Name: "Крем для рук", SellPrice: 20000, BuyPrice: 12000, Quantity: 100},
		e.oil:   {Name: "Олія для кутикули", SellPrice: 15000, BuyPrice: 9000, Quantity: 100},
	}
	s, err := domain.NewSale(domain.Draft{
		PersonID: person, SoldAt: &at,
		Lines:    []domain.LineDraft{{ItemID: e.cream, Quantity: 2}, {ItemID: e.oil, Quantity: 1}},
		Discount: domain.Discount{Kind: domain.Percent, Percent: 10},
	}, items, at.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	stored, err := e.repo.Insert(ctx, org, s)
	if err != nil {
		t.Fatal(err)
	}
	return stored
}

func TestInsertAndGet(t *testing.T) {
	e := setup(t)
	s := e.sell(t, e.a, e.olena, may10)
	if !platformpg.IsUUID(string(s.ID)) || s.Org != e.a || s.CreatedAt.IsZero() {
		t.Fatalf("stored = %+v", s)
	}
	got, err := e.repo.Get(ctx, e.a, s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.PersonID != e.olena || !got.SoldAt.Equal(may10) || got.Status != domain.Completed || got.CancelledAt != nil {
		t.Fatalf("got = %+v", got)
	}
	if got.Subtotal != 55000 || got.DiscountAmount != 5500 || got.Final != 49500 || got.Cost != 33000 {
		t.Fatalf("amounts = %+v", got)
	}
	if got.Discount != (domain.Discount{Kind: domain.Percent, Percent: 10}) {
		t.Fatalf("discount = %+v", got.Discount)
	}
	want := []domain.Line{
		{ItemID: e.cream, ItemName: "Крем для рук", Quantity: 2, UnitPrice: 20000, UnitCost: 12000, Final: 36000},
		{ItemID: e.oil, ItemName: "Олія для кутикули", Quantity: 1, UnitPrice: 15000, UnitCost: 9000, Final: 13500},
	}
	if len(got.Lines) != 2 || got.Lines[0] != want[0] || got.Lines[1] != want[1] {
		t.Fatalf("lines = %+v", got.Lines)
	}
	for _, id := range []domain.ID{"not-a-uuid", domain.ID(testinfra.NewUUID())} {
		if _, err := e.repo.Get(ctx, e.a, id); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("get %q err = %v", id, err)
		}
	}
}

func TestDiscountKindsRoundTrip(t *testing.T) {
	e := setup(t)
	for _, d := range []domain.Discount{
		{Kind: domain.NoDiscount},
		{Kind: domain.Amount, Amount: 1000},
		{Kind: domain.FinalPrice, FinalPrice: 18000},
	} {
		at := may10
		s, err := domain.NewSale(domain.Draft{PersonID: e.olena, SoldAt: &at, Lines: []domain.LineDraft{{ItemID: e.cream, Quantity: 1}}, Discount: d},
			map[string]domain.Stock{e.cream: {Name: "Крем", SellPrice: 20000, BuyPrice: 12000}}, at)
		if err != nil {
			t.Fatal(err)
		}
		stored, err := e.repo.Insert(ctx, e.a, s)
		if err != nil {
			t.Fatal(err)
		}
		got, err := e.repo.Get(ctx, e.a, stored.ID)
		if err != nil || got.Discount != d || got.Final != s.Final {
			t.Fatalf("%v: got %+v final %d, %v", d.Kind, got.Discount, got.Final, err)
		}
	}
}

func TestCancelAndLock(t *testing.T) {
	e := setup(t)
	s := e.sell(t, e.a, e.olena, may10)
	at := may10.Add(time.Hour)
	if err := e.repo.SetCancelled(ctx, e.a, s.ID, at); err != nil {
		t.Fatal(err)
	}
	got, err := e.repo.Lock(ctx, e.a, s.ID)
	if err != nil || got.Status != domain.Cancelled || got.CancelledAt == nil || !got.CancelledAt.Equal(at) {
		t.Fatalf("locked = %+v, %v", got, err)
	}
	if err := e.repo.SetCancelled(ctx, e.b, s.ID, at); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("other organization cancel err = %v", err)
	}
}

func TestChecks(t *testing.T) {
	e := setup(t)
	s := e.sell(t, e.a, e.olena, may10)
	bad := map[string]string{
		"discount over subtotal":        `UPDATE sales.sales SET discount_minor = subtotal_minor + 1, final_minor = -1 WHERE id = $1`,
		"final not subtotal − discount": `UPDATE sales.sales SET final_minor = final_minor + 1 WHERE id = $1`,
		"percent without value":         `UPDATE sales.sales SET discount_percent = NULL WHERE id = $1`,
		"cancelled without time":        `UPDATE sales.sales SET status = 'cancelled' WHERE id = $1`,
		"unknown status":                `UPDATE sales.sales SET status = 'refunded' WHERE id = $1`,
		"zero quantity":                 `UPDATE sales.sale_lines SET quantity = 0 WHERE sale_id = $1`,
		"same item twice":               `UPDATE sales.sale_lines SET item_id = (SELECT item_id FROM sales.sale_lines WHERE sale_id = $1 AND position = 0) WHERE sale_id = $1`,
		"line of another organization": `INSERT INTO sales.sale_lines (organization_id, sale_id, position, item_id, item_name, quantity, unit_price_minor, unit_cost_minor, line_final_minor)
			VALUES (gen_random_uuid(), $1, 9, gen_random_uuid(), 'x', 1, 0, 0, 0)`,
	}
	for name, sql := range bad {
		t.Run(name, func(t *testing.T) {
			if _, err := e.pool.Exec(ctx, sql, string(s.ID)); err == nil {
				t.Fatal("accepted")
			}
		})
	}
}

func TestListNewestFirstWithFilters(t *testing.T) {
	e := setup(t)
	first := e.sell(t, e.a, e.olena, may10.AddDate(0, 0, -8))
	second := e.sell(t, e.a, e.iryna, may10)
	e.sell(t, e.a, e.olena, may10.AddDate(0, 1, 0)) // June
	e.sell(t, e.b, e.olena, may10)                  // organization B
	may := app.Range{From: time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC), To: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)}

	list, err := e.repo.List(ctx, e.a, app.Query{Range: may})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].ID != second.ID || list[1].ID != first.ID || len(list[0].Lines) != 2 || list[0].Lines[1].ItemID != e.oil {
		t.Fatalf("list = %+v", list)
	}
	olena, err := e.repo.List(ctx, e.a, app.Query{Range: may, PersonID: e.olena})
	if err != nil || len(olena) != 1 || olena[0].ID != first.ID {
		t.Fatalf("person filter = %+v, %v", olena, err)
	}
	none, err := e.repo.List(ctx, e.a, app.Query{Range: may, PersonID: "not-a-uuid"})
	if err != nil || len(none) != 0 {
		t.Fatalf("bad person filter = %+v, %v", none, err)
	}
}

func TestStatisticsSkipCancelledSales(t *testing.T) {
	e := setup(t)
	e.sell(t, e.a, e.olena, may10.AddDate(0, 0, -8))
	late := e.sell(t, e.a, e.olena, may10)
	cancelled := e.sell(t, e.a, e.olena, may10.AddDate(0, 0, 2))
	if err := e.repo.SetCancelled(ctx, e.a, cancelled.ID, may10); err != nil {
		t.Fatal(err)
	}
	e.sell(t, e.a, e.iryna, may10.AddDate(0, -2, 0)) // March
	e.sell(t, e.b, e.olena, may10.AddDate(0, 0, 5))  // organization B

	act, err := e.repo.PeopleActivity(ctx, e.a, []string{e.olena, e.iryna, testinfra.NewUUID(), "not-a-uuid"})
	if err != nil {
		t.Fatal(err)
	}
	o := act[e.olena]
	if o.Total != 2 || o.Last == nil || o.Last.ID != late.ID || !o.Last.At.Equal(may10) || o.Last.Final != 49500 {
		t.Fatalf("olena = %+v (last %+v)", o, o.Last)
	}
	if len(act) != 2 || act[e.iryna].Total != 1 {
		t.Fatalf("activity = %+v", act)
	}

	may := app.Range{From: time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC), To: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)}
	stats, err := e.repo.ItemStats(ctx, e.a, []string{e.cream, e.oil, "not-a-uuid"}, may)
	if err != nil {
		t.Fatal(err)
	}
	// Two May sales: the cream's share is 360,00 − 240,00 each, the oil's 135,00 − 90,00.
	cream, oil := stats[e.cream], stats[e.oil]
	if cream.Sold != 4 || cream.Profit != 24000 || cream.LastSoldAt == nil || !cream.LastSoldAt.Equal(may10) {
		t.Fatalf("cream = %+v", cream)
	}
	if oil.Sold != 2 || oil.Profit != 9000 {
		t.Fatalf("oil = %+v", oil)
	}

	june := app.Range{From: may.To, To: may.To.AddDate(0, 1, 0)}
	stats, err = e.repo.ItemStats(ctx, e.a, []string{e.cream}, june)
	if err != nil || stats[e.cream].Sold != 0 || stats[e.cream].Profit != 0 || !stats[e.cream].LastSoldAt.Equal(may10) {
		t.Fatalf("june cream = %+v, %v", stats[e.cream], err)
	}

	profit, err := e.repo.Profit(ctx, e.a, may)
	if err != nil || profit != 2*16500 {
		t.Fatalf("profit = %d, %v", profit, err)
	}
	if profit, err = e.repo.Profit(ctx, e.b, may); err != nil || profit != 16500 {
		t.Fatalf("organization B profit = %d, %v", profit, err)
	}
}

func TestOrganizationsAreIsolated(t *testing.T) {
	e := setup(t)
	s := e.sell(t, e.a, e.olena, may10)
	if _, err := e.repo.Get(ctx, e.b, s.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("get from B err = %v", err)
	}
	if _, err := e.repo.Lock(ctx, e.b, s.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("lock from B err = %v", err)
	}
	all := app.Range{From: may10.AddDate(-1, 0, 0), To: may10.AddDate(1, 0, 0)}
	list, err := e.repo.List(ctx, e.b, app.Query{Range: all})
	if err != nil || len(list) != 0 {
		t.Fatalf("B list = %+v, %v", list, err)
	}
	act, err := e.repo.PeopleActivity(ctx, e.b, []string{e.olena})
	if err != nil || len(act) != 0 {
		t.Fatalf("B activity = %+v, %v", act, err)
	}
	stats, err := e.repo.ItemStats(ctx, e.b, []string{e.cream}, all)
	if err != nil || len(stats) != 0 {
		t.Fatalf("B stats = %+v, %v", stats, err)
	}
}

// finance: completed sales as income, free ones left out.
func TestIncome(t *testing.T) {
	e := setup(t)
	kyiv, _ := time.LoadLocation("Europe/Kyiv")
	at := func(d, h int) time.Time { return time.Date(2026, 5, d, h, 0, 0, 0, kyiv) }
	day := e.sell(t, e.a, e.olena, at(13, 12))
	// 22:30 UTC on the 13th is the 14th in Kyiv.
	night := e.sell(t, e.a, e.iryna, time.Date(2026, 5, 13, 22, 30, 0, 0, time.UTC))
	cancelled := e.sell(t, e.a, e.olena, at(14, 10))
	if err := e.repo.SetCancelled(ctx, e.a, cancelled.ID, at(14, 11)); err != nil {
		t.Fatal(err)
	}
	e.sell(t, e.a, e.olena, at(15, 0))  // after the range
	e.sell(t, e.b, e.olena, at(14, 12)) // another organization
	free := e.sell(t, e.a, e.olena, at(14, 13))
	if _, err := e.pool.Exec(ctx, `UPDATE sales.sales SET discount_kind = 'final_price', discount_percent = NULL,
		discount_minor = subtotal_minor, final_minor = 0 WHERE id = $1`, string(free.ID)); err != nil {
		t.Fatal(err)
	}
	rng := app.Range{From: at(13, 0), To: at(15, 0)}

	days, err := e.repo.IncomeByDay(ctx, e.a, rng, kyiv)
	if err != nil || len(days) != 2 || days[0].Amount != 49500 || days[1].Amount != 49500 ||
		!days[0].Day.Equal(time.Date(2026, 5, 13, 0, 0, 0, 0, time.UTC)) || !days[1].Day.Equal(time.Date(2026, 5, 14, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("by day = %+v %v", days, err)
	}
	list, total, err := e.repo.LatestIncome(ctx, e.a, rng, 10)
	if err != nil || total != 2 || len(list) != 2 {
		t.Fatalf("latest = %+v total %d %v", list, total, err)
	}
	if list[0].ID != night.ID || list[0].PersonID != e.iryna || list[0].Final != 49500 || list[1].ID != day.ID {
		t.Fatalf("latest = %+v", list)
	}
	if list, total, err := e.repo.LatestIncome(ctx, e.a, rng, 1); err != nil || total != 2 || len(list) != 1 || list[0].ID != night.ID {
		t.Fatalf("latest one = %+v total %d %v", list, total, err)
	}
}
