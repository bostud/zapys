package http_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/organization"
	storagehttp "github.com/bostud/zapys/apps/api/internal/modules/storage/adapters/http"
	"github.com/bostud/zapys/apps/api/internal/modules/storage/app"
	"github.com/bostud/zapys/apps/api/internal/modules/storage/app/apptest"
	"github.com/bostud/zapys/apps/api/internal/modules/storage/domain"
)

type response struct {
	status int
	body   string
}

func (r response) json(t *testing.T) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal([]byte(r.body), &v); err != nil {
		t.Fatalf("body %q: %v", r.body, err)
	}
	return v
}

func (r response) errorBody(t *testing.T) map[string]any {
	t.Helper()
	e, _ := r.json(t)["error"].(map[string]any)
	return e
}

func (r response) fields(t *testing.T) map[string]string {
	t.Helper()
	list, _ := r.errorBody(t)["fields"].([]any)
	out := map[string]string{}
	for _, f := range list {
		m := f.(map[string]any)
		out[m["field"].(string)] = m["code"].(string)
	}
	return out
}

type server struct {
	t     *testing.T
	mux   *http.ServeMux
	org   organization.Organization
	sales *apptest.Sales
}

// now is Wednesday 2026-05-13 12:00 in Kyiv.
var now = time.Date(2026, 5, 13, 9, 0, 0, 0, time.UTC)

func newServer(t *testing.T) *server {
	t.Helper()
	sales := &apptest.Sales{}
	svc := app.NewService(apptest.NewMemRepo(), apptest.NoTx{}, func() time.Time { return now })
	svc.SetSalesSource(sales)
	mux := http.NewServeMux()
	storagehttp.Register(mux, svc, slog.New(slog.DiscardHandler), func() time.Time { return now })
	kyiv, _ := time.LoadLocation("Europe/Kyiv")
	return &server{t: t, mux: mux, sales: sales, org: organization.Organization{ID: "org-a", Currency: "UAH", Location: kyiv}}
}

func (s *server) as(id string) *server {
	c := *s
	c.org.ID = id
	return &c
}

func (s *server) do(method, target, body string) response {
	s.t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, target, r)
	req = req.WithContext(organization.WithOrg(context.Background(), s.org))
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, req)
	return response{status: rec.Code, body: rec.Body.String()}
}

func (s *server) create(body string) map[string]any {
	s.t.Helper()
	res := s.do("POST", "/api/storage/items", body)
	if res.status != http.StatusCreated {
		s.t.Fatalf("create = %d %s", res.status, res.body)
	}
	return res.json(s.t)
}

func amount(t *testing.T, v any) float64 {
	t.Helper()
	m, ok := v.(map[string]any)
	if !ok || m["currency"] != "UAH" {
		t.Fatalf("amount = %v", v)
	}
	return m["amount"].(float64)
}

func list(t *testing.T, res response) ([]map[string]any, map[string]any) {
	t.Helper()
	if res.status != http.StatusOK {
		t.Fatalf("list = %d %s", res.status, res.body)
	}
	body := res.json(t)
	raw := body["items"].([]any)
	out := make([]map[string]any, len(raw))
	for i, v := range raw {
		out[i] = v.(map[string]any)
	}
	return out, body
}

const cream = `{"name":"Крем для рук","quantity":10,"buyPrice":12000,"sellPrice":20000}`

func TestCreate_ComputedValuesAndFirstReceipt(t *testing.T) {
	s := newServer(t)
	it := s.create(cream)
	if it["name"] != "Крем для рук" || it["unit"] != "шт" || it["quantity"] != float64(10) || it["receivedTotal"] != float64(10) || it["archived"] != false {
		t.Fatalf("item = %v", it)
	}
	for key, want := range map[string]float64{"buyPrice": 12000, "sellPrice": 20000, "unitProfit": 8000, "stockCost": 120000, "stockValue": 200000, "stockProfit": 80000} {
		if got := amount(t, it[key]); got != want {
			t.Errorf("%s = %v, want %v", key, got, want)
		}
	}

	res := s.do("GET", "/api/storage/items/"+it["id"].(string)+"/movements", "")
	moves, _ := list(t, res)
	if len(moves) != 1 || moves[0]["kind"] != "receipt" || moves[0]["quantity"] != float64(10) || amount(t, moves[0]["totalCost"]) != 120000 {
		t.Fatalf("movements = %v", moves)
	}
}

func TestCreate_Validation(t *testing.T) {
	s := newServer(t)
	cases := map[string]map[string]string{
		`{"name":"Крем","quantity":-1,"buyPrice":0,"sellPrice":0}`:  {"quantity": "negative"},
		`{"name":"","buyPrice":0,"sellPrice":0}`:                    {"name": "required"},
		`{"name":"Крем","buyPrice":-1,"sellPrice":0}`:               {"buyPrice": "negative"},
		`{"name":"Крем","sellPrice":0}`:                             {"buyPrice": "required"},
		`{"name":"Крем","buyPrice":0}`:                              {"sellPrice": "required"},
		`{"name":"Крем","quantity":1.5,"buyPrice":0,"sellPrice":0}`: {"quantity": "invalid"},
	}
	for body, want := range cases {
		res := s.do("POST", "/api/storage/items", body)
		if res.status != http.StatusUnprocessableEntity {
			t.Errorf("%s = %d %s", body, res.status, res.body)
			continue
		}
		got := res.fields(t)
		for f, c := range want {
			if got[f] != c {
				t.Errorf("%s: fields = %v, want %s %s", body, got, f, c)
			}
		}
	}
}

func TestCreate_DuplicateNamesTheExistingItem(t *testing.T) {
	s := newServer(t)
	first := s.create(cream)
	res := s.do("POST", "/api/storage/items", `{"name":"крем для рук","buyPrice":0,"sellPrice":0}`)
	if res.status != http.StatusConflict {
		t.Fatalf("duplicate = %d %s", res.status, res.body)
	}
	e := res.errorBody(t)
	if e["code"] != "item_name_taken" || e["id"] != first["id"] {
		t.Fatalf("error = %v, want item_name_taken with id %v", e, first["id"])
	}
}

func TestGetAndUpdate(t *testing.T) {
	s := newServer(t)
	id := s.create(cream)["id"].(string)

	res := s.do("GET", "/api/storage/items/"+id, "")
	if res.status != http.StatusOK || res.json(t)["name"] != "Крем для рук" {
		t.Fatalf("get = %d %s", res.status, res.body)
	}
	res = s.do("PATCH", "/api/storage/items/"+id, `{"unit":"тюб","sellPrice":21000}`)
	if res.status != http.StatusOK {
		t.Fatalf("patch = %d %s", res.status, res.body)
	}
	if it := res.json(t); it["unit"] != "тюб" || amount(t, it["sellPrice"]) != 21000 || amount(t, it["buyPrice"]) != 12000 {
		t.Fatalf("patched = %v", it)
	}

	res = s.do("PATCH", "/api/storage/items/"+id, `{"quantity":50}`)
	if res.status != http.StatusUnprocessableEntity || res.fields(t)["quantity"] != "read_only" {
		t.Fatalf("quantity patch = %d %s", res.status, res.body)
	}
	if !strings.Contains(res.errorBody(t)["message"].(string), "надходженням") {
		t.Fatalf("message should explain receipts and write-offs: %s", res.body)
	}
	if res := s.do("PATCH", "/api/storage/items/"+id, `{"buyPrice":null}`); res.status != http.StatusUnprocessableEntity || res.fields(t)["buyPrice"] != "required" {
		t.Fatalf("null price = %d %s", res.status, res.body)
	}
	if res := s.as("org-b").do("GET", "/api/storage/items/"+id, ""); res.status != http.StatusNotFound {
		t.Fatalf("another org = %d", res.status)
	}
}

func TestReceiptsAndWriteOffs(t *testing.T) {
	s := newServer(t)
	id := s.create(cream)["id"].(string)
	base := "/api/storage/items/" + id

	res := s.do("POST", base+"/receipts", `{"quantity":3,"totalCost":40000}`)
	if res.status != http.StatusCreated {
		t.Fatalf("receipt = %d %s", res.status, res.body)
	}
	if it := res.json(t); it["quantity"] != float64(13) || amount(t, it["buyPrice"]) != 13333 {
		t.Fatalf("after receipt = %v", it)
	}
	if res := s.do("POST", base+"/receipts", `{"quantity":2,"unitCost":12500}`); res.status != http.StatusCreated || amount(t, res.json(t)["buyPrice"]) != 12500 {
		t.Fatalf("unit cost receipt = %d %s", res.status, res.body)
	}
	if res := s.do("POST", base+"/receipts", `{"quantity":5}`); res.status != http.StatusCreated || res.json(t)["quantity"] != float64(20) {
		t.Fatalf("receipt without a cost = %d %s", res.status, res.body)
	}
	if res := s.do("POST", base+"/receipts", `{"quantity":0}`); res.status != http.StatusUnprocessableEntity || res.fields(t)["quantity"] != "invalid" {
		t.Fatalf("zero receipt = %d %s", res.status, res.body)
	}
	if res := s.do("POST", base+"/receipts", `{"quantity":1,"unitCost":1,"totalCost":1}`); res.fields(t)["totalCost"] != "conflict" {
		t.Fatalf("both costs = %d %s", res.status, res.body)
	}

	res = s.do("POST", base+"/write-offs", `{"quantity":2,"reason":"defect"}`)
	if res.status != http.StatusCreated || res.json(t)["quantity"] != float64(18) {
		t.Fatalf("write-off = %d %s", res.status, res.body)
	}
	res = s.do("POST", base+"/write-offs", `{"quantity":19,"reason":"inventory"}`)
	if res.status != http.StatusConflict || res.errorBody(t)["code"] != "insufficient_stock" {
		t.Fatalf("too much = %d %s", res.status, res.body)
	}
	if res := s.do("POST", base+"/write-offs", `{"quantity":1,"reason":"other"}`); res.fields(t)["comment"] != "required" {
		t.Fatalf("other without a comment = %d %s", res.status, res.body)
	}

	moves, _ := list(t, s.do("GET", base+"/movements", ""))
	if len(moves) != 5 || moves[0]["kind"] != "write_off" || moves[0]["quantity"] != float64(-2) || moves[0]["reason"] != "defect" {
		t.Fatalf("movements = %v", moves)
	}
	if moves[0]["occurredAt"] != "2026-05-13T12:00:00+03:00" {
		t.Errorf("occurredAt = %v, want the organization's zone", moves[0]["occurredAt"])
	}
	if moves[1]["unitCost"] != nil || moves[1]["totalCost"] != nil {
		t.Errorf("receipt without a cost = %v", moves[1])
	}
	if amount(t, moves[3]["unitCost"]) != 13333 || amount(t, moves[3]["totalCost"]) != 40000 {
		t.Errorf("receipt with a total = %v", moves[3])
	}
	if got, _ := s.do("GET", base, "").json(t)["receivedTotal"].(float64); got != 20 {
		t.Errorf("receivedTotal = %v, want 20", got)
	}
	if res := s.as("org-b").do("GET", base+"/movements", ""); res.status != http.StatusNotFound {
		t.Fatalf("another org's history = %d", res.status)
	}
}

func TestArchiveAndRestore(t *testing.T) {
	s := newServer(t)
	id := s.create(cream)["id"].(string)
	if res := s.do("POST", "/api/storage/items/"+id+"/archive", ""); res.status != http.StatusOK || res.json(t)["archived"] != true {
		t.Fatalf("archive = %d %s", res.status, res.body)
	}
	if items, body := list(t, s.do("GET", "/api/storage/items", "")); len(items) != 0 || amount(t, body["totals"].(map[string]any)["stockValue"]) != 0 {
		t.Fatalf("archived item listed or counted: %v", body)
	}
	if items, _ := list(t, s.do("GET", "/api/storage/items?filter=archived", "")); len(items) != 1 {
		t.Fatalf("archive filter = %v", items)
	}
	if res := s.do("POST", "/api/storage/items/"+id+"/restore", ""); res.status != http.StatusOK || res.json(t)["archived"] != false {
		t.Fatalf("restore = %d %s", res.status, res.body)
	}
}

func TestList(t *testing.T) {
	s := newServer(t)
	s.create(cream)
	s.create(`{"name":"Пилка","buyPrice":5000,"sellPrice":4000}`)

	items, body := list(t, s.do("GET", "/api/storage/items", ""))
	if len(items) != 2 || items[0]["name"] != "Крем для рук" {
		t.Fatalf("items = %v", items)
	}
	sales := items[0]["sales"].(map[string]any)
	if sales["lastSoldDate"] != nil || sales["sold"] != float64(0) || amount(t, sales["profit"]) != 0 {
		t.Fatalf("sales without data = %v", sales)
	}
	if amount(t, items[1]["unitProfit"]) != -1000 {
		t.Fatalf("loss = %v", items[1]["unitProfit"])
	}
	totals := body["totals"].(map[string]any)
	if amount(t, totals["stockCost"]) != 120000 || amount(t, totals["stockValue"]) != 200000 || amount(t, totals["stockProfit"]) != 80000 || amount(t, totals["salesProfit"]) != 0 {
		t.Fatalf("totals = %v", totals)
	}
	p := body["period"].(map[string]any)
	if p["period"] != "month" || p["from"] != "2026-05-01T00:00:00+03:00" {
		t.Fatalf("default period = %v", p)
	}

	if items, _ := list(t, s.do("GET", "/api/storage/items?filter=out_of_stock", "")); len(items) != 1 || items[0]["name"] != "Пилка" {
		t.Fatalf("out of stock = %v", items)
	}
	if items, _ := list(t, s.do("GET", "/api/storage/items?filter=in_stock", "")); len(items) != 1 || items[0]["name"] != "Крем для рук" {
		t.Fatalf("in stock = %v", items)
	}
	if items, _ := list(t, s.do("GET", "/api/storage/items?q=%D0%BF%D0%B8%D0%BB", "")); len(items) != 1 || items[0]["name"] != "Пилка" {
		t.Fatalf("search = %v", items)
	}

	_, body = list(t, s.do("GET", "/api/storage/items?period=quarter&date=2026-02-10", ""))
	if p := body["period"].(map[string]any); p["period"] != "quarter" || p["from"] != "2026-01-01T00:00:00+02:00" {
		t.Fatalf("quarter = %v", p)
	}
	if !s.sales.Asked.From.Equal(time.Date(2025, 12, 31, 22, 0, 0, 0, time.UTC)) {
		t.Fatalf("sales asked for %v", s.sales.Asked)
	}

	for target, field := range map[string]string{
		"/api/storage/items?filter=sold":    "filter",
		"/api/storage/items?period=day":     "period",
		"/api/storage/items?date=2026-13-1": "date",
	} {
		if res := s.do("GET", target, ""); res.status != http.StatusUnprocessableEntity || res.fields(t)[field] == "" {
			t.Errorf("%s = %d %s", target, res.status, res.body)
		}
	}
	if items, _ := list(t, s.as("org-b").do("GET", "/api/storage/items", "")); len(items) != 0 {
		t.Fatalf("another org sees %v", items)
	}
}

func TestList_SalesStats(t *testing.T) {
	s := newServer(t)
	id := s.create(cream)["id"].(string)
	sold := time.Date(2026, 5, 10, 21, 30, 0, 0, time.UTC) // 11 May in Kyiv
	s.sales.Stats = map[domain.ID]app.SalesStats{domain.ID(id): {LastSoldAt: &sold, Sold: 3, Profit: 24000}}
	s.sales.Profit = 24000

	items, body := list(t, s.do("GET", "/api/storage/items", ""))
	sales := items[0]["sales"].(map[string]any)
	if sales["lastSoldDate"] != "2026-05-11" || sales["sold"] != float64(3) || amount(t, sales["profit"]) != 24000 {
		t.Fatalf("sales = %v", sales)
	}
	if amount(t, body["totals"].(map[string]any)["salesProfit"]) != 24000 {
		t.Fatalf("totals = %v", body["totals"])
	}
}

func TestNotFound(t *testing.T) {
	s := newServer(t)
	for _, c := range []struct{ method, target, body string }{
		{"GET", "/api/storage/items/nope", ""},
		{"PATCH", "/api/storage/items/nope", `{"name":"x"}`},
		{"POST", "/api/storage/items/nope/receipts", `{"quantity":1}`},
		{"POST", "/api/storage/items/nope/write-offs", `{"quantity":1,"reason":"defect"}`},
		{"POST", "/api/storage/items/nope/archive", ""},
		{"GET", "/api/storage/items/nope/movements", ""},
	} {
		if res := s.do(c.method, c.target, c.body); res.status != http.StatusNotFound || res.errorBody(t)["code"] != "not_found" {
			t.Errorf("%s %s = %d %s", c.method, c.target, res.status, res.body)
		}
	}
}
