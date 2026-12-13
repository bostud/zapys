package bootstrap

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/bostud/zapys/apps/api/internal/modules/organization"
	platformpg "github.com/bostud/zapys/apps/api/internal/platform/postgres"
	"github.com/bostud/zapys/apps/api/internal/testinfra"
	"github.com/bostud/zapys/apps/api/migrations"
)

// dataAPI is the organization data endpoints wired as in production, with
// the organization put in the context directly (no session).
type dataAPI struct {
	t    *testing.T
	mux  *http.ServeMux
	a, b organization.Organization
}

func newDataAPI(t *testing.T) *dataAPI {
	t.Helper()
	ctx := context.Background()
	url, _ := testinfra.Postgres(t)
	log := slog.New(slog.DiscardHandler)
	if err := platformpg.Migrate(ctx, url, migrations.FS, log); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := platformpg.NewPool(ctx, url, 10)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	mux := http.NewServeMux()
	registerData(mux, pool, log)
	a, b := testinfra.TwoOrganizations(t)
	return &dataAPI{t: t, mux: mux, a: a, b: b}
}

type reply struct {
	status int
	body   map[string]any
	raw    string
}

func (d *dataAPI) call(org organization.Organization, method, target, body string) reply {
	d.t.Helper()
	req := httptest.NewRequestWithContext(organization.WithOrg(context.Background(), org), method, target, strings.NewReader(body))
	rec := httptest.NewRecorder()
	d.mux.ServeHTTP(rec, req)
	out := reply{status: rec.Code, raw: rec.Body.String()}
	_ = json.Unmarshal(rec.Body.Bytes(), &out.body)
	return out
}

func (d *dataAPI) must(org organization.Organization, method, target, body string, status int) map[string]any {
	d.t.Helper()
	r := d.call(org, method, target, body)
	if r.status != status {
		d.t.Fatalf("%s %s = %d %s, want %d", method, target, r.status, r.raw, status)
	}
	return r.body
}

func amountOf(v any) float64 {
	m, _ := v.(map[string]any)
	f, _ := m["amount"].(float64)
	return f
}

// row finds the storage list row of an item.
func (d *dataAPI) row(org organization.Organization, itemID string) (row, totals map[string]any) {
	d.t.Helper()
	list := d.must(org, "GET", "/api/storage/items", "", http.StatusOK)
	totals, _ = list["totals"].(map[string]any)
	for _, it := range list["items"].([]any) {
		if m := it.(map[string]any); m["id"] == itemID {
			return m, totals
		}
	}
	d.t.Fatalf("item %s not in the list", itemID)
	return nil, nil
}

func (d *dataAPI) movements(org organization.Organization, itemID string) []any {
	d.t.Helper()
	return d.must(org, "GET", "/api/storage/items/"+itemID+"/movements", "", http.StatusOK)["items"].([]any)
}

func TestSaleAcrossPeopleAndStorage(t *testing.T) {
	d := newDataAPI(t)
	a := d.a
	person := d.must(a, "POST", "/api/people", `{"fullName":"Олена Коваль"}`, http.StatusCreated)["id"].(string)
	cream := d.must(a, "POST", "/api/storage/items", `{"name":"Крем для рук","quantity":16,"buyPrice":12000,"sellPrice":20000}`, http.StatusCreated)["id"].(string)
	oil := d.must(a, "POST", "/api/storage/items", `{"name":"Олія для кутикули","quantity":5,"buyPrice":9000,"sellPrice":15000}`, http.StatusCreated)["id"].(string)
	sale := func(oilQty int) string {
		return fmt.Sprintf(`{"personId":%q,"lines":[{"itemId":%q,"quantity":2},{"itemId":%q,"quantity":%d}],"discount":{"kind":"percent","percent":10}}`,
			person, cream, oil, oilQty)
	}

	// Atomicity: one short item refuses the whole sale.
	short := d.call(a, "POST", "/api/sales", sale(6))
	if short.status != http.StatusConflict {
		t.Fatalf("short sale = %d %s", short.status, short.raw)
	}
	e := short.body["error"].(map[string]any)
	items := e["items"].([]any)
	if e["code"] != "insufficient_stock" || len(items) != 1 || items[0].(map[string]any)["itemId"] != oil || items[0].(map[string]any)["available"] != float64(5) {
		t.Fatalf("short error = %v", e)
	}
	if r, _ := d.row(a, cream); r["quantity"] != float64(16) {
		t.Fatalf("cream after refused sale = %v", r["quantity"])
	}
	if len(d.movements(a, cream)) != 1 || len(d.movements(a, oil)) != 1 {
		t.Fatal("a refused sale left movements")
	}
	if list := d.must(a, "GET", "/api/sales", "", http.StatusOK); len(list["items"].([]any)) != 0 {
		t.Fatalf("a refused sale was stored: %v", list)
	}

	// The sale: 550,00 − 10 % = 495,00, cost 330,00.
	made := d.must(a, "POST", "/api/sales", sale(1), http.StatusCreated)
	id := made["id"].(string)
	if amountOf(made["final"]) != 49500 || amountOf(made["profit"]) != 16500 {
		t.Fatalf("sale = %v", made)
	}

	card := d.must(a, "GET", "/api/people/"+person, "", http.StatusOK)["activity"].(map[string]any)
	last, _ := card["lastSale"].(map[string]any)
	if card["totalSales"] != float64(1) || last["id"] != id || amountOf(last["amount"]) != 49500 {
		t.Fatalf("person activity = %v", card)
	}
	creamRow, totals := d.row(a, cream)
	creamSales := creamRow["sales"].(map[string]any)
	if creamRow["quantity"] != float64(14) || creamSales["sold"] != float64(2) || amountOf(creamSales["profit"]) != 12000 || creamSales["lastSoldDate"] == nil {
		t.Fatalf("cream row = %v", creamRow)
	}
	oilRow, _ := d.row(a, oil)
	if oilRow["quantity"] != float64(4) || amountOf(oilRow["sales"].(map[string]any)["profit"]) != 4500 {
		t.Fatalf("oil row = %v", oilRow)
	}
	if amountOf(totals["salesProfit"]) != 16500 {
		t.Fatalf("totals = %v", totals)
	}
	mv := d.movements(a, cream)[0].(map[string]any)
	if mv["kind"] != "sale" || mv["quantity"] != float64(-2) || mv["saleId"] != id {
		t.Fatalf("cream movement = %v", mv)
	}

	// Another organization sees nothing.
	d.must(d.b, "GET", "/api/sales/"+id, "", http.StatusNotFound)
	if list := d.must(d.b, "GET", "/api/sales", "", http.StatusOK); len(list["items"].([]any)) != 0 {
		t.Fatalf("B sees sales: %v", list)
	}
	d.must(d.b, "POST", "/api/sales/"+id+"/cancel", "", http.StatusNotFound)

	// Cancelling puts everything back.
	if c := d.must(a, "POST", "/api/sales/"+id+"/cancel", "", http.StatusOK); c["status"] != "cancelled" {
		t.Fatalf("cancelled = %v", c)
	}
	d.must(a, "POST", "/api/sales/"+id+"/cancel", "", http.StatusConflict)
	card = d.must(a, "GET", "/api/people/"+person, "", http.StatusOK)["activity"].(map[string]any)
	if card["totalSales"] != float64(0) || card["lastSale"] != nil {
		t.Fatalf("person activity after cancel = %v", card)
	}
	creamRow, totals = d.row(a, cream)
	creamSales = creamRow["sales"].(map[string]any)
	if creamRow["quantity"] != float64(16) || creamSales["sold"] != float64(0) || creamSales["lastSoldDate"] != nil || amountOf(totals["salesProfit"]) != 0 {
		t.Fatalf("cream after cancel = %v, totals %v", creamRow, totals)
	}
	back := d.movements(a, cream)[0].(map[string]any)
	if back["kind"] != "sale_return" || back["quantity"] != float64(2) || back["saleId"] != id {
		t.Fatalf("cream return movement = %v", back)
	}
	list := d.must(a, "GET", "/api/sales", "", http.StatusOK)
	if len(list["items"].([]any)) != 1 || list["totals"].(map[string]any)["count"] != float64(0) {
		t.Fatalf("list after cancel = %v", list)
	}
}

func TestSaleChecksPeopleAndItemsOfTheOrganization(t *testing.T) {
	d := newDataAPI(t)
	person := d.must(d.a, "POST", "/api/people", `{"fullName":"Олена"}`, http.StatusCreated)["id"].(string)
	item := d.must(d.a, "POST", "/api/storage/items", `{"name":"Крем","quantity":3,"buyPrice":1,"sellPrice":2}`, http.StatusCreated)["id"].(string)
	body := fmt.Sprintf(`{"personId":%q,"lines":[{"itemId":%q,"quantity":1}]}`, person, item)
	r := d.call(d.b, "POST", "/api/sales", body)
	if r.status != http.StatusUnprocessableEntity || !strings.Contains(r.raw, `"personId"`) || !strings.Contains(r.raw, `"lines[0].itemId"`) {
		t.Fatalf("B selling A's person and item = %d %s", r.status, r.raw)
	}
	d.must(d.a, "POST", "/api/people/"+person+"/archive", "", http.StatusOK)
	if r := d.call(d.a, "POST", "/api/sales", body); r.status != http.StatusUnprocessableEntity || !strings.Contains(r.raw, `"archived"`) {
		t.Fatalf("archived person = %d %s", r.status, r.raw)
	}
}

func TestLastUnitIsSoldOnce(t *testing.T) {
	d := newDataAPI(t)
	person := d.must(d.a, "POST", "/api/people", `{"fullName":"Олена"}`, http.StatusCreated)["id"].(string)
	item := d.must(d.a, "POST", "/api/storage/items", `{"name":"Крем","quantity":1,"buyPrice":100,"sellPrice":200}`, http.StatusCreated)["id"].(string)
	body := fmt.Sprintf(`{"personId":%q,"lines":[{"itemId":%q,"quantity":1}]}`, person, item)

	const buyers = 8
	statuses := make([]int, buyers)
	var wg sync.WaitGroup
	for i := range buyers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := httptest.NewRequestWithContext(organization.WithOrg(context.Background(), d.a), "POST", "/api/sales", strings.NewReader(body))
			rec := httptest.NewRecorder()
			d.mux.ServeHTTP(rec, req)
			statuses[i] = rec.Code
		}()
	}
	wg.Wait()
	created, short := 0, 0
	for _, s := range statuses {
		switch s {
		case http.StatusCreated:
			created++
		case http.StatusConflict:
			short++
		}
	}
	if created != 1 || short != buyers-1 {
		t.Fatalf("statuses = %v", statuses)
	}
	if r, _ := d.row(d.a, item); r["quantity"] != float64(0) {
		t.Fatalf("quantity = %v", r["quantity"])
	}
	if list := d.must(d.a, "GET", "/api/sales", "", http.StatusOK); len(list["items"].([]any)) != 1 {
		t.Fatalf("sales = %v", list["items"])
	}
}
