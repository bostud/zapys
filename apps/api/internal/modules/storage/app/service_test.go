package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/storage/app"
	"github.com/bostud/zapys/apps/api/internal/modules/storage/app/apptest"
	"github.com/bostud/zapys/apps/api/internal/modules/storage/domain"
)

var ctx = context.Background()

const (
	orgA = domain.OrgID("org-a")
	orgB = domain.OrgID("org-b")
)

var (
	now = time.Date(2026, 5, 13, 9, 0, 0, 0, time.UTC)
	may = app.Range{From: time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC), To: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)}
)

func newService(t *testing.T) (*app.Service, *apptest.MemRepo) {
	t.Helper()
	repo := apptest.NewMemRepo()
	return app.NewService(repo, apptest.NoTx{}, func() time.Time { return now }), repo
}

func create(t *testing.T, svc *app.Service, org domain.OrgID, name string, qty int64) domain.Item {
	t.Helper()
	it, err := svc.CreateItem(ctx, org, domain.Draft{Name: name, BuyPrice: 12000, SellPrice: 20000}, qty)
	if err != nil {
		t.Fatal(err)
	}
	return it
}

func ptr[T any](v T) *T { return &v }

func code(err error, field string) string {
	var v *domain.ValidationError
	if errors.As(err, &v) {
		for _, f := range v.Fields {
			if f.Field == field {
				return f.Code
			}
		}
	}
	return ""
}

func TestCreateItem_InitialQuantityIsTheFirstReceipt(t *testing.T) {
	svc, _ := newService(t)
	it := create(t, svc, orgA, "Крем для рук", 10)
	if it.Quantity != 10 || it.ReceivedTotal != 10 || it.Unit != "шт" {
		t.Fatalf("item = %+v", it)
	}
	moves, err := svc.Movements(ctx, orgA, it.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(moves) != 1 || moves[0].Kind != domain.Receipt || moves[0].QuantityDelta != 10 ||
		*moves[0].UnitCost != 12000 || *moves[0].TotalCost != 120000 || !moves[0].OccurredAt.Equal(now) {
		t.Fatalf("movements = %+v", moves)
	}

	empty := create(t, svc, orgA, "Пилка", 0)
	if moves, _ := svc.Movements(ctx, orgA, empty.ID); len(moves) != 0 {
		t.Fatalf("no initial quantity, no movement: %+v", moves)
	}
}

func TestCreateItem_Invalid(t *testing.T) {
	svc, _ := newService(t)
	_, err := svc.CreateItem(ctx, orgA, domain.Draft{Name: "Крем"}, -1)
	if code(err, "quantity") != "negative" {
		t.Fatalf("err = %v", err)
	}
}

func TestCreateItem_DuplicateNamesTheExistingItem(t *testing.T) {
	svc, _ := newService(t)
	first := create(t, svc, orgA, "Крем для рук", 10)
	_, err := svc.CreateItem(ctx, orgA, domain.Draft{Name: " крем ДЛЯ рук"}, 0)
	var taken *domain.NameTakenError
	if !errors.As(err, &taken) || taken.ID != first.ID {
		t.Fatalf("err = %v, want NameTakenError with %s", err, first.ID)
	}
	if _, err := svc.CreateItem(ctx, orgB, domain.Draft{Name: "Крем для рук"}, 0); err != nil {
		t.Fatalf("another organization may use the name: %v", err)
	}
}

func TestUpdateItem(t *testing.T) {
	svc, _ := newService(t)
	it := create(t, svc, orgA, "Крем", 10)
	got, err := svc.UpdateItem(ctx, orgA, it.ID, app.Patch{Name: ptr("Крем для рук"), Unit: ptr("тюб"), SellPrice: ptr(int64(21000))})
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Крем для рук" || got.Unit != "тюб" || got.SellPrice != 21000 || got.BuyPrice != 12000 || got.Quantity != 10 {
		t.Fatalf("item = %+v", got)
	}

	_, err = svc.UpdateItem(ctx, orgA, it.ID, app.Patch{Quantity: ptr(int64(50))})
	if code(err, "quantity") != "read_only" {
		t.Fatalf("a direct quantity change: err = %v", err)
	}
	if _, err := svc.UpdateItem(ctx, orgA, it.ID, app.Patch{BuyPrice: ptr(int64(-1))}); code(err, "buyPrice") != "negative" {
		t.Fatalf("err = %v", err)
	}
	if _, err := svc.UpdateItem(ctx, orgB, it.ID, app.Patch{Name: ptr("x")}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("another org's item: err = %v", err)
	}
}

func TestReceiveAndWriteOff(t *testing.T) {
	svc, _ := newService(t)
	it := create(t, svc, orgA, "Крем для рук", 10)

	it, err := svc.Receive(ctx, orgA, it.ID, domain.ReceiptDraft{Quantity: 3, TotalCost: ptr(int64(40000))})
	if err != nil || it.Quantity != 13 || it.BuyPrice != 13333 {
		t.Fatalf("after receipt: %+v %v", it, err)
	}
	it, err = svc.Receive(ctx, orgA, it.ID, domain.ReceiptDraft{Quantity: 5})
	if err != nil || it.Quantity != 18 || it.BuyPrice != 13333 {
		t.Fatalf("receipt without a cost: %+v %v", it, err)
	}
	it, err = svc.WriteOff(ctx, orgA, it.ID, domain.WriteOffDraft{Quantity: 2, Reason: "defect"})
	if err != nil || it.Quantity != 16 || it.ReceivedTotal != 18 {
		t.Fatalf("after write-off: %+v %v", it, err)
	}

	_, err = svc.WriteOff(ctx, orgA, it.ID, domain.WriteOffDraft{Quantity: 17, Reason: "inventory"})
	if !errors.Is(err, domain.ErrInsufficientStock) {
		t.Fatalf("err = %v, want ErrInsufficientStock", err)
	}
	if got, _ := svc.GetItem(ctx, orgA, it.ID); got.Quantity != 16 {
		t.Fatalf("quantity changed to %d", got.Quantity)
	}

	moves, _ := svc.Movements(ctx, orgA, it.ID)
	kinds := make([]domain.MovementKind, len(moves))
	for i, m := range moves {
		kinds[i] = m.Kind
	}
	want := []domain.MovementKind{domain.WriteOff, domain.Receipt, domain.Receipt, domain.Receipt}
	if len(kinds) != len(want) {
		t.Fatalf("kinds = %v, want %v (newest first)", kinds, want)
	}
	for i := range want {
		if kinds[i] != want[i] {
			t.Fatalf("kinds = %v, want %v (newest first)", kinds, want)
		}
	}
	if moves[0].Reason != "defect" {
		t.Fatalf("write-off reason = %q", moves[0].Reason)
	}

	if _, err := svc.Receive(ctx, orgA, it.ID, domain.ReceiptDraft{}); code(err, "quantity") != "invalid" {
		t.Fatalf("err = %v", err)
	}
	if _, err := svc.Receive(ctx, orgB, it.ID, domain.ReceiptDraft{Quantity: 1}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("another org's item: err = %v", err)
	}
	if _, err := svc.Movements(ctx, orgB, it.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("another org's history: err = %v", err)
	}
}

func names(l app.List) []string {
	out := make([]string, len(l.Rows))
	for i, r := range l.Rows {
		out[i] = r.Name
	}
	return out
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestList_FiltersAndTotals(t *testing.T) {
	svc, _ := newService(t)
	create(t, svc, orgA, "Крем", 10) // 1 200 / 2 000 / 800
	create(t, svc, orgA, "Пилка", 0) // out of stock
	old := create(t, svc, orgA, "Лак", 5)
	if _, err := svc.Archive(ctx, orgA, old.ID); err != nil {
		t.Fatal(err)
	}
	create(t, svc, orgB, "Крем B", 3)

	list := func(f app.Filter) app.List {
		t.Helper()
		l, err := svc.List(ctx, orgA, app.ListQuery{Filter: f, Range: may})
		if err != nil {
			t.Fatal(err)
		}
		return l
	}

	all := list(app.Filter{Stock: app.AllActive})
	if got := names(all); !equal(got, []string{"Крем", "Пилка"}) {
		t.Fatalf("all = %v", got)
	}
	if all.Totals != (domain.Values{StockCost: 120000, StockValue: 200000, StockProfit: 80000}) {
		t.Fatalf("totals = %+v, want active items only", all.Totals)
	}
	if r := all.Rows[0]; r.Values.UnitProfit != 8000 || r.Values.StockValue != 200000 {
		t.Fatalf("row values = %+v", r.Values)
	}
	if r := all.Rows[0]; r.Sales.LastSoldAt != nil || r.Sales.Sold != 0 || r.Sales.Profit != 0 || all.SalesProfit != 0 {
		t.Fatalf("no sales yet: %+v %d", r.Sales, all.SalesProfit)
	}

	if got := names(list(app.Filter{Stock: app.InStock})); !equal(got, []string{"Крем"}) {
		t.Fatalf("in stock = %v", got)
	}
	if got := names(list(app.Filter{Stock: app.OutOfStock})); !equal(got, []string{"Пилка"}) {
		t.Fatalf("out of stock = %v", got)
	}
	if got := names(list(app.Filter{Stock: app.Archived})); !equal(got, []string{"Лак"}) {
		t.Fatalf("archived = %v", got)
	}
	if got := names(list(app.Filter{Search: "пил"})); !equal(got, []string{"Пилка"}) {
		t.Fatalf("search = %v", got)
	}

	if _, err := svc.Restore(ctx, orgA, old.ID); err != nil {
		t.Fatal(err)
	}
	if got := names(list(app.Filter{})); !equal(got, []string{"Крем", "Лак", "Пилка"}) {
		t.Fatalf("after restore = %v", got)
	}
}

func TestList_SalesFromTheSource(t *testing.T) {
	svc, _ := newService(t)
	it := create(t, svc, orgA, "Крем", 10)
	sold := time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC)
	src := &apptest.Sales{Stats: map[domain.ID]app.SalesStats{it.ID: {LastSoldAt: &sold, Sold: 2, Profit: 16000}}, Profit: 16000}
	svc.SetSalesSource(src)

	l, err := svc.List(ctx, orgA, app.ListQuery{Range: may})
	if err != nil {
		t.Fatal(err)
	}
	if s := l.Rows[0].Sales; s.Sold != 2 || s.Profit != 16000 || !s.LastSoldAt.Equal(sold) || l.SalesProfit != 16000 {
		t.Fatalf("sales = %+v, total %d", s, l.SalesProfit)
	}
	if src.Asked != may {
		t.Fatalf("asked for %+v", src.Asked)
	}
}

func TestArchive_IsIdempotent(t *testing.T) {
	svc, _ := newService(t)
	it := create(t, svc, orgA, "Крем", 1)
	a, _ := svc.Archive(ctx, orgA, it.ID)
	b, err := svc.Archive(ctx, orgA, it.ID)
	if err != nil || !b.Archived() || !b.ArchivedAt.Equal(*a.ArchivedAt) {
		t.Fatalf("second archive = %+v %v", b, err)
	}
}

func TestParseStock(t *testing.T) {
	for in, want := range map[string]app.Stock{"": app.AllActive, "all": app.AllActive, "in_stock": app.InStock, "out_of_stock": app.OutOfStock, "archived": app.Archived} {
		if got, ok := app.ParseStock(in); !ok || got != want {
			t.Errorf("ParseStock(%q) = %q %v", in, got, ok)
		}
	}
	if _, ok := app.ParseStock("sold"); ok {
		t.Error("unknown filter accepted")
	}
}
