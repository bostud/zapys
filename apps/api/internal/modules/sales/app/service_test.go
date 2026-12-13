package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/sales/app"
	"github.com/bostud/zapys/apps/api/internal/modules/sales/app/apptest"
	"github.com/bostud/zapys/apps/api/internal/modules/sales/domain"
)

const (
	org    = domain.OrgID("org-a")
	olena  = "person-olena"
	iryna  = "person-iryna"
	cream  = "item-cream"
	oil    = "item-oil"
	gone   = "person-archived"
	nobody = "person-missing"
)

var now = time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC)

type world struct {
	svc   *app.Service
	repo  *apptest.MemRepo
	stock *apptest.Storage
}

func newWorld(t *testing.T) world {
	t.Helper()
	repo := &apptest.MemRepo{}
	stock := &apptest.Storage{Items: map[string]domain.Stock{
		cream: {Name: "Крем для рук", SellPrice: 20000, BuyPrice: 12000, Quantity: 16},
		oil:   {Name: "Олія для кутикули", SellPrice: 15000, BuyPrice: 9000, Quantity: 5},
	}}
	people := apptest.People{
		ByID:     map[string]string{olena: "Олена Коваль", iryna: "Ірина Бойко", gone: "Архівна"},
		Archived: map[string]bool{gone: true},
	}
	tx := apptest.Tx{Parts: []apptest.Snapshotter{repo, stock}}
	return world{svc: app.NewService(repo, tx, people, stock, func() time.Time { return now }), repo: repo, stock: stock}
}

func basket(person string) domain.Draft {
	return domain.Draft{
		PersonID: person,
		Lines:    []domain.LineDraft{{ItemID: cream, Quantity: 2}, {ItemID: oil, Quantity: 1}},
		Discount: domain.Discount{Kind: domain.Percent, Percent: 10},
	}
}

func fields(t *testing.T, err error) map[string]string {
	t.Helper()
	var v *domain.ValidationError
	if !errors.As(err, &v) {
		t.Fatalf("err = %v, want a validation error", err)
	}
	out := map[string]string{}
	for _, f := range v.Fields {
		out[f.Field] = f.Code
	}
	return out
}

func TestCreateSaleDeductsStock(t *testing.T) {
	w := newWorld(t)
	card, err := w.svc.Create(context.Background(), org, basket(olena))
	if err != nil {
		t.Fatal(err)
	}
	if card.ID == "" || card.PersonName != "Олена Коваль" || card.Final != 49500 || card.Cost != 33000 || card.Profit() != 16500 {
		t.Fatalf("card = %+v", card)
	}
	if !card.SoldAt.Equal(now) || card.Status != domain.Completed {
		t.Fatalf("soldAt %v status %v", card.SoldAt, card.Status)
	}
	if w.stock.Quantity(cream) != 14 || w.stock.Quantity(oil) != 4 {
		t.Fatalf("stock cream %d oil %d", w.stock.Quantity(cream), w.stock.Quantity(oil))
	}
	got, err := w.svc.Get(context.Background(), org, card.ID)
	if err != nil || got.Final != 49500 || got.PersonName != "Олена Коваль" || len(got.Lines) != 2 {
		t.Fatalf("get = %+v, %v", got, err)
	}
}

func TestCreateSaleChecksThePerson(t *testing.T) {
	cases := map[string]struct{ person, code string }{
		"archived": {gone, "archived"},
		"missing":  {nobody, "not_found"},
		"empty":    {"", "required"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			_, err := w.svc.Create(context.Background(), org, basket(tc.person))
			if got := fields(t, err)["personId"]; got != tc.code {
				t.Fatalf("personId = %q, want %q", got, tc.code)
			}
			if len(w.repo.All()) != 0 || w.stock.Quantity(cream) != 16 {
				t.Fatal("a refused sale changed something")
			}
		})
	}
}

func TestCreateSaleReportsLineAndPersonErrorsTogether(t *testing.T) {
	w := newWorld(t)
	d := basket(gone)
	d.Lines[1].ItemID = "item-archived"
	f := fields(t, mustFail(w.svc.Create(context.Background(), org, d)))
	if f["personId"] != "archived" || f["lines[1].itemId"] != "not_found" {
		t.Fatalf("fields = %v", f)
	}
}

func mustFail(_ app.Card, err error) error { return err }

func TestCreateSaleShortOfStockRollsBack(t *testing.T) {
	w := newWorld(t)
	d := basket(olena)
	d.Lines[1].Quantity = 6
	_, err := w.svc.Create(context.Background(), org, d)
	var short *domain.InsufficientStockError
	if !errors.As(err, &short) || !errors.Is(err, domain.ErrInsufficientStock) {
		t.Fatalf("err = %v", err)
	}
	want := domain.Shortage{ItemID: oil, Name: "Олія для кутикули", Available: 5}
	if len(short.Items) != 1 || short.Items[0] != want {
		t.Fatalf("short = %+v", short.Items)
	}
	if len(w.repo.All()) != 0 || w.stock.Quantity(cream) != 16 || w.stock.Quantity(oil) != 5 {
		t.Fatalf("rolled back? sales %d cream %d oil %d", len(w.repo.All()), w.stock.Quantity(cream), w.stock.Quantity(oil))
	}
}

func TestCreateSaleItemGoneMeanwhile(t *testing.T) {
	w := newWorld(t)
	w.stock.Unavailable = true
	_, err := w.svc.Create(context.Background(), org, basket(olena))
	if f := fields(t, err); f["lines"] != "not_found" {
		t.Fatalf("fields = %v", f)
	}
	if len(w.repo.All()) != 0 {
		t.Fatal("sale stored")
	}
}

func TestCancelSaleReturnsStockOnce(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	card, err := w.svc.Create(ctx, org, basket(olena))
	if err != nil {
		t.Fatal(err)
	}
	cancelled, err := w.svc.Cancel(ctx, org, card.ID)
	if err != nil {
		t.Fatal(err)
	}
	if cancelled.Status != domain.Cancelled || cancelled.CancelledAt == nil || cancelled.PersonName != "Олена Коваль" {
		t.Fatalf("cancelled = %+v", cancelled)
	}
	if w.stock.Quantity(cream) != 16 || w.stock.Quantity(oil) != 5 {
		t.Fatalf("stock cream %d oil %d", w.stock.Quantity(cream), w.stock.Quantity(oil))
	}
	if _, err := w.svc.Cancel(ctx, org, card.ID); !errors.Is(err, domain.ErrAlreadyCancelled) {
		t.Fatalf("second cancel err = %v", err)
	}
	if w.stock.Quantity(cream) != 16 || w.stock.Returned[card.ID] != 1 {
		t.Fatalf("second cancel changed stock: cream %d returns %d", w.stock.Quantity(cream), w.stock.Returned[card.ID])
	}
	if _, err := w.svc.Cancel(ctx, "org-b", card.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("other organization err = %v", err)
	}
}

func TestListSales(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	at := func(day int) *time.Time { t := time.Date(2026, 5, day, 10, 0, 0, 0, time.UTC); return &t }
	sell := func(person string, day int, final int64) app.Card {
		d := domain.Draft{PersonID: person, SoldAt: at(day), Lines: []domain.LineDraft{{ItemID: cream, Quantity: 1}},
			Discount: domain.Discount{Kind: domain.FinalPrice, FinalPrice: final}}
		c, err := w.svc.Create(ctx, org, d)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	sell(olena, 2, 19000)
	sell(iryna, 5, 20000)
	cancelled := sell(olena, 8, 10000)
	if _, err := w.svc.Cancel(ctx, org, cancelled.ID); err != nil {
		t.Fatal(err)
	}
	may := app.Range{From: time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC), To: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)}

	list, err := w.svc.List(ctx, org, app.Query{Range: may})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Sales) != 3 || list.Sales[0].ID != cancelled.ID || list.Sales[0].Status != domain.Cancelled || list.Sales[2].PersonName != "Олена Коваль" {
		t.Fatalf("sales = %+v", list.Sales)
	}
	want := app.Totals{Count: 2, Revenue: 39000, Discount: 1000, Cost: 24000, Profit: 15000}
	if list.Totals != want {
		t.Fatalf("totals = %+v, want %+v", list.Totals, want)
	}

	mine, err := w.svc.List(ctx, org, app.Query{Range: may, PersonID: olena})
	if err != nil || len(mine.Sales) != 2 || mine.Totals.Count != 1 || mine.Totals.Revenue != 19000 {
		t.Fatalf("person filter = %+v, %v", mine, err)
	}

	june := app.Range{From: may.To, To: may.To.AddDate(0, 1, 0)}
	empty, err := w.svc.List(ctx, org, app.Query{Range: june})
	if err != nil || len(empty.Sales) != 0 || empty.Totals != (app.Totals{}) {
		t.Fatalf("june = %+v, %v", empty, err)
	}
}
