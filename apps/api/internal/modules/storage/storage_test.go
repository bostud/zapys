package storage_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bostud/zapys/apps/api/internal/modules/organization"
	"github.com/bostud/zapys/apps/api/internal/modules/storage"
	platformpg "github.com/bostud/zapys/apps/api/internal/platform/postgres"
	"github.com/bostud/zapys/apps/api/internal/testinfra"
	"github.com/bostud/zapys/apps/api/migrations"
)

var ctx = context.Background()

type env struct {
	mod  *storage.Module
	pool *pgxpool.Pool
	mux  *http.ServeMux
	a, b organization.Organization
}

func setup(t *testing.T) env {
	t.Helper()
	url, _ := testinfra.Postgres(t)
	if err := platformpg.Migrate(ctx, url, migrations.FS, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	pool, err := platformpg.NewPool(ctx, url, 8)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	mod := storage.New(storage.Deps{Postgres: pool, Log: slog.New(slog.DiscardHandler)})
	mux := http.NewServeMux()
	mod.RegisterHTTP(mux)
	a, b := testinfra.TwoOrganizations(t)
	return env{mod: mod, pool: pool, mux: mux, a: a, b: b}
}

// item adds an item over HTTP and returns its id.
func (e env) item(t *testing.T, org organization.Organization, body string) string {
	t.Helper()
	req := httptest.NewRequest("POST", "/api/storage/items", strings.NewReader(body))
	req = req.WithContext(organization.WithOrg(ctx, org))
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", rec.Code, rec.Body)
	}
	var v struct{ ID string }
	_ = json.Unmarshal(rec.Body.Bytes(), &v)
	return v.ID
}

func (e env) quantity(t *testing.T, id string) int64 {
	t.Helper()
	var q int64
	if err := e.pool.QueryRow(ctx, "SELECT quantity FROM storage.items WHERE id = $1", id).Scan(&q); err != nil {
		t.Fatal(err)
	}
	return q
}

func (e env) movements(t *testing.T, saleID string) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(ctx, "SELECT count(*) FROM storage.movements WHERE sale_id = $1", saleID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestForSale(t *testing.T) {
	e := setup(t)
	cream := e.item(t, e.a, `{"name":"Крем","quantity":3,"buyPrice":12000,"sellPrice":20000}`)
	other := e.item(t, e.b, `{"name":"Крем B","quantity":3,"buyPrice":1,"sellPrice":2}`)

	got, err := e.mod.ForSale(ctx, e.a.ID, []string{cream, other, "nope"})
	if err != nil {
		t.Fatal(err)
	}
	want := storage.SaleItem{ID: cream, Name: "Крем", Unit: "шт", SellPrice: 20000, BuyPrice: 12000, Quantity: 3}
	if len(got) != 1 || got[cream] != want {
		t.Fatalf("for sale = %+v", got)
	}
}

func TestDeductAndReturn_InTheCallersTransaction(t *testing.T) {
	e := setup(t)
	cream := e.item(t, e.a, `{"name":"Крем","quantity":3,"buyPrice":12000,"sellPrice":20000}`)
	file := e.item(t, e.a, `{"name":"Пилка","quantity":5,"buyPrice":5000,"sellPrice":8000}`)
	tx := platformpg.NewTxManager(e.pool)
	lines := []storage.Line{{ItemID: cream, Quantity: 2}, {ItemID: file, Quantity: 1}}

	// The caller's transaction fails after the deduction: nothing changes.
	sale := testinfra.NewUUID()
	boom := errors.New("saving the sale failed")
	err := tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := e.mod.Deduct(ctx, e.a.ID, sale, lines); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	if e.quantity(t, cream) != 3 || e.quantity(t, file) != 5 || e.movements(t, sale) != 0 {
		t.Fatal("a rolled back sale must leave stock and history unchanged")
	}

	// Committed: deducted, then returned.
	if err := tx.WithinTx(ctx, func(ctx context.Context) error { return e.mod.Deduct(ctx, e.a.ID, sale, lines) }); err != nil {
		t.Fatal(err)
	}
	if e.quantity(t, cream) != 1 || e.quantity(t, file) != 4 || e.movements(t, sale) != 2 {
		t.Fatal("deduction not stored")
	}
	if err := tx.WithinTx(ctx, func(ctx context.Context) error { return e.mod.Return(ctx, e.a.ID, sale) }); err != nil {
		t.Fatal(err)
	}
	if err := e.mod.Return(ctx, e.a.ID, sale); err != nil {
		t.Fatal(err)
	}
	if e.quantity(t, cream) != 3 || e.quantity(t, file) != 5 || e.movements(t, sale) != 4 {
		t.Fatalf("after return: cream %d, file %d, movements %d", e.quantity(t, cream), e.quantity(t, file), e.movements(t, sale))
	}
}

func TestDeduct_ShortItemsAreNamed(t *testing.T) {
	e := setup(t)
	cream := e.item(t, e.a, `{"name":"Крем","quantity":1,"buyPrice":12000,"sellPrice":20000}`)
	file := e.item(t, e.a, `{"name":"Пилка","quantity":5,"buyPrice":5000,"sellPrice":8000}`)
	sale := testinfra.NewUUID()

	err := e.mod.Deduct(ctx, e.a.ID, sale, []storage.Line{{ItemID: cream, Quantity: 2}, {ItemID: file, Quantity: 1}})
	var short *storage.InsufficientStockError
	if !errors.As(err, &short) || len(short.ItemIDs) != 1 || short.ItemIDs[0] != cream || !errors.Is(err, storage.ErrInsufficientStock) {
		t.Fatalf("err = %v", err)
	}
	if e.quantity(t, file) != 5 || e.movements(t, sale) != 0 {
		t.Fatal("a failed deduction changed stock")
	}
	if err := e.mod.Deduct(ctx, e.b.ID, sale, []storage.Line{{ItemID: file, Quantity: 1}}); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("another org's item: %v", err)
	}
}

func TestSalesSource(t *testing.T) {
	e := setup(t)
	cream := e.item(t, e.a, `{"name":"Крем","quantity":1,"buyPrice":12000,"sellPrice":20000}`)
	sold := time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC)
	e.mod.SetSalesSource(fakeSales{cream: {LastSoldAt: &sold, Sold: 2, Profit: 16000}})

	req := httptest.NewRequest("GET", "/api/storage/items?date=2026-05-13", nil)
	req = req.WithContext(organization.WithOrg(ctx, e.a))
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), `"sold":2`) || !strings.Contains(rec.Body.String(), `"lastSoldDate":"2026-05-10"`) {
		t.Fatalf("list = %s", rec.Body)
	}
}

type fakeSales map[string]storage.SalesStats

func (f fakeSales) ForItems(_ context.Context, _ string, ids []string, _ storage.Range) (map[string]storage.SalesStats, error) {
	out := map[string]storage.SalesStats{}
	for _, id := range ids {
		if s, ok := f[id]; ok {
			out[id] = s
		}
	}
	return out, nil
}

func (f fakeSales) Total(context.Context, string, storage.Range) (int64, error) { return 0, nil }
