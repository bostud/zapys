package postgres_test

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bostud/zapys/apps/api/internal/modules/storage/adapters/postgres"
	"github.com/bostud/zapys/apps/api/internal/modules/storage/app"
	"github.com/bostud/zapys/apps/api/internal/modules/storage/domain"
	platformpg "github.com/bostud/zapys/apps/api/internal/platform/postgres"
	"github.com/bostud/zapys/apps/api/internal/testinfra"
	"github.com/bostud/zapys/apps/api/migrations"
)

var ctx = context.Background()

type env struct {
	repo *postgres.Items
	pool *pgxpool.Pool
	svc  *app.Service
	a, b domain.OrgID
}

func setup(t *testing.T) env {
	t.Helper()
	url, _ := testinfra.Postgres(t)
	if err := platformpg.Migrate(ctx, url, migrations.FS, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := platformpg.NewPool(ctx, url, 25)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	a, b := testinfra.TwoOrganizations(t)
	repo := postgres.NewItems(pool)
	svc := app.NewService(repo, platformpg.NewTxManager(pool), time.Now)
	return env{repo: repo, pool: pool, svc: svc, a: domain.OrgID(a.ID), b: domain.OrgID(b.ID)}
}

func (e env) create(t *testing.T, org domain.OrgID, name string, qty int64) domain.Item {
	t.Helper()
	it, err := e.svc.CreateItem(ctx, org, domain.Draft{Name: name, BuyPrice: 12000, SellPrice: 20000}, qty)
	if err != nil {
		t.Fatal(err)
	}
	return it
}

func ptr[T any](v T) *T { return &v }

func names(list []domain.Item) []string {
	out := make([]string, len(list))
	for i, it := range list {
		out[i] = it.Name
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

func TestItems_CRUDAndMovements(t *testing.T) {
	e := setup(t)
	it := e.create(t, e.a, "Крем для рук", 10)
	if it.ID == "" || it.Org != e.a || it.Unit != "шт" || it.Quantity != 10 || it.ReceivedTotal != 10 || it.CreatedAt.IsZero() {
		t.Fatalf("created = %+v", it)
	}

	it, err := e.svc.Receive(ctx, e.a, it.ID, domain.ReceiptDraft{Quantity: 3, TotalCost: ptr(int64(40000))})
	if err != nil || it.Quantity != 13 || it.BuyPrice != 13333 || it.ReceivedTotal != 13 {
		t.Fatalf("after receipt = %+v %v", it, err)
	}
	if _, err := e.svc.Receive(ctx, e.a, it.ID, domain.ReceiptDraft{Quantity: 5}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.WriteOff(ctx, e.a, it.ID, domain.WriteOffDraft{Quantity: 2, Reason: "other", Comment: "подарунок"}); err != nil {
		t.Fatal(err)
	}
	got, err := e.repo.Get(ctx, e.a, it.ID)
	if err != nil || got.Quantity != 16 || got.ReceivedTotal != 18 {
		t.Fatalf("stored = %+v %v, want quantity 16 and 18 received", got, err)
	}

	moves, err := e.repo.Movements(ctx, e.a, it.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(moves) != 4 {
		t.Fatalf("movements = %+v", moves)
	}
	w, r := moves[0], moves[2]
	if w.Kind != domain.WriteOff || w.QuantityDelta != -2 || w.Reason != "other" || w.Comment != "подарунок" || w.UnitCost != nil {
		t.Fatalf("newest = %+v", w)
	}
	if r.Kind != domain.Receipt || r.QuantityDelta != 3 || *r.UnitCost != 13333 || *r.TotalCost != 40000 || r.OccurredAt.IsZero() {
		t.Fatalf("receipt = %+v", r)
	}
	if moves[3].QuantityDelta != 10 {
		t.Fatalf("oldest = %+v, want the initial quantity", moves[3])
	}

	got.Name, got.Unit, got.SellPrice = "Крем для рук SPF", "тюб", 21000
	at := time.Now()
	got.ArchivedAt = &at
	saved, err := e.repo.Save(ctx, got)
	if err != nil || saved.Name != "Крем для рук SPF" || saved.Unit != "тюб" || saved.SellPrice != 21000 || !saved.Archived() || saved.Quantity != 16 {
		t.Fatalf("saved = %+v %v", saved, err)
	}
	if !saved.UpdatedAt.After(it.UpdatedAt) {
		t.Error("updated_at not advanced")
	}

	if _, err := e.repo.Get(ctx, e.a, "not-a-uuid"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("bad id: %v", err)
	}
	if _, err := e.repo.Get(ctx, e.a, domain.ID(testinfra.NewUUID())); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing id: %v", err)
	}
}

func TestItems_NameIsUniqueAndNamesTheExistingItem(t *testing.T) {
	e := setup(t)
	first := e.create(t, e.a, "Крем для рук", 0)
	other := e.create(t, e.a, "Пилка", 0)

	_, err := e.repo.Insert(ctx, e.a, domain.Details{Name: "крем для рук", Unit: "шт"})
	var taken *domain.NameTakenError
	if !errors.As(err, &taken) || taken.ID != first.ID {
		t.Fatalf("insert duplicate: %v", err)
	}
	other.Name = " КРЕМ для рук"
	if _, err := e.repo.Save(ctx, other); !errors.As(err, &taken) || taken.ID != first.ID {
		t.Fatalf("rename to a duplicate: %v", err)
	}
	// Archived items keep their names.
	at := time.Now()
	first.ArchivedAt = &at
	if _, err := e.repo.Save(ctx, first); err != nil {
		t.Fatal(err)
	}
	if _, err := e.repo.Insert(ctx, e.a, domain.Details{Name: "Крем для рук", Unit: "шт"}); !errors.Is(err, domain.ErrNameTaken) {
		t.Fatalf("archived name reused: %v", err)
	}
	if _, err := e.repo.Insert(ctx, e.b, domain.Details{Name: "Крем для рук", Unit: "шт"}); err != nil {
		t.Fatalf("another organization may use the name: %v", err)
	}
}

func TestItems_ListFiltersOrderAndTotals(t *testing.T) {
	e := setup(t)
	e.create(t, e.a, "Ялинка", 1)
	e.create(t, e.a, "Єнот", 0)
	e.create(t, e.a, "Ґудзик", 2)
	e.create(t, e.a, "Аромасвічка", 10)
	old := e.create(t, e.a, "Лак", 5)
	if _, err := e.svc.Archive(ctx, e.a, old.ID); err != nil {
		t.Fatal(err)
	}

	list := func(f app.Filter) []string {
		t.Helper()
		items, err := e.repo.List(ctx, e.a, f)
		if err != nil {
			t.Fatal(err)
		}
		return names(items)
	}
	if got := list(app.Filter{Stock: app.AllActive}); !equal(got, []string{"Аромасвічка", "Ґудзик", "Єнот", "Ялинка"}) {
		t.Fatalf("all = %v, want the Ukrainian alphabet", got)
	}
	if got := list(app.Filter{Stock: app.InStock}); !equal(got, []string{"Аромасвічка", "Ґудзик", "Ялинка"}) {
		t.Fatalf("in stock = %v", got)
	}
	if got := list(app.Filter{Stock: app.OutOfStock}); !equal(got, []string{"Єнот"}) {
		t.Fatalf("out of stock = %v", got)
	}
	if got := list(app.Filter{Stock: app.Archived}); !equal(got, []string{"Лак"}) {
		t.Fatalf("archived = %v", got)
	}
	if got := list(app.Filter{Search: "  СВІЧ "}); !equal(got, []string{"Аромасвічка"}) {
		t.Fatalf("search = %v", got)
	}
	if got := list(app.Filter{Search: "%"}); len(got) != 0 {
		t.Fatalf("a %% search matches literally: %v", got)
	}

	totals, err := e.repo.Totals(ctx, e.a)
	if err != nil {
		t.Fatal(err)
	}
	// 13 active units at 120,00 / 200,00; the archived 5 do not count.
	if totals != (domain.Values{StockCost: 156000, StockValue: 260000, StockProfit: 104000}) {
		t.Fatalf("totals = %+v", totals)
	}
}

func TestItems_ConstraintsAreTheLastLine(t *testing.T) {
	e := setup(t)
	it := e.create(t, e.a, "Крем", 1)
	if _, err := e.pool.Exec(ctx, "UPDATE storage.items SET quantity = -1 WHERE id = $1", string(it.ID)); platformpg.Code(err) != "23514" {
		t.Fatalf("negative quantity: %v, want a check violation", err)
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO storage.movements (organization_id, item_id, kind, quantity_delta, occurred_at)
		VALUES ($1, $2, 'write_off', -1, now())`, string(e.a), string(it.ID)); platformpg.Code(err) != "23514" {
		t.Fatalf("write-off without a reason: %v, want a check violation", err)
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO storage.movements (organization_id, item_id, kind, quantity_delta, occurred_at)
		VALUES ($1, $2, 'receipt', 1, now())`, string(e.b), string(it.ID)); platformpg.Code(err) != "23503" {
		t.Fatalf("movement of another organization's item: %v, want a foreign key violation", err)
	}
}

func TestItems_ConcurrentWriteOffsNeverGoBelowZero(t *testing.T) {
	e := setup(t)
	it := e.create(t, e.a, "Крем", 10)

	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		ok, shrt int
		other    []error
	)
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := e.svc.WriteOff(ctx, e.a, it.ID, domain.WriteOffDraft{Quantity: 1, Reason: "inventory"})
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				ok++
			case errors.Is(err, domain.ErrInsufficientStock):
				shrt++
			default:
				other = append(other, err)
			}
		}()
	}
	wg.Wait()
	if ok != 10 || shrt != 10 || len(other) > 0 {
		t.Fatalf("succeeded %d, insufficient %d, other %v; want 10 and 10", ok, shrt, other)
	}

	var quantity, sum int64
	if err := e.pool.QueryRow(ctx, `
		SELECT i.quantity, (SELECT sum(quantity_delta) FROM storage.movements m WHERE m.item_id = i.id)
		  FROM storage.items i WHERE i.id = $1`, string(it.ID)).Scan(&quantity, &sum); err != nil {
		t.Fatal(err)
	}
	if quantity != 0 || sum != quantity {
		t.Fatalf("quantity %d, sum of movements %d; want both 0", quantity, sum)
	}
}

func TestItems_TwoOrganizations(t *testing.T) {
	e := setup(t)
	it := e.create(t, e.b, "Крем B", 5)

	if _, err := e.repo.Get(ctx, e.a, it.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("get: %v", err)
	}
	if _, err := e.repo.Lock(ctx, e.a, it.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("lock: %v", err)
	}
	foreign := it
	foreign.Org = e.a
	if _, err := e.repo.Save(ctx, foreign); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("save: %v", err)
	}
	if _, err := e.repo.Move(ctx, foreign, domain.Movement{Kind: domain.Receipt, QuantityDelta: 1, OccurredAt: time.Now()}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("move: %v", err)
	}
	if moves, err := e.repo.Movements(ctx, e.a, it.ID); err != nil || len(moves) != 0 {
		t.Fatalf("movements = %+v %v", moves, err)
	}
	if items, _ := e.repo.List(ctx, e.a, app.Filter{}); len(items) != 0 {
		t.Fatalf("list = %v", names(items))
	}
	if totals, _ := e.repo.Totals(ctx, e.a); totals != (domain.Values{}) {
		t.Fatalf("totals = %+v", totals)
	}
	if got, _ := e.repo.Get(ctx, e.b, it.ID); got.Quantity != 5 {
		t.Fatalf("B's item changed: %+v", got)
	}
}
