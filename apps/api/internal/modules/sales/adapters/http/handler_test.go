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
	saleshttp "github.com/bostud/zapys/apps/api/internal/modules/sales/adapters/http"
	"github.com/bostud/zapys/apps/api/internal/modules/sales/app"
	"github.com/bostud/zapys/apps/api/internal/modules/sales/app/apptest"
	"github.com/bostud/zapys/apps/api/internal/modules/sales/domain"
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

const (
	olena = "person-olena"
	cream = "item-cream"
	oil   = "item-oil"
)

// now is Wednesday 2026-05-13 12:00 in Kyiv.
var now = time.Date(2026, 5, 13, 9, 0, 0, 0, time.UTC)

type server struct {
	t     *testing.T
	mux   *http.ServeMux
	org   organization.Organization
	stock *apptest.Storage
}

func newServer(t *testing.T) *server {
	t.Helper()
	repo := &apptest.MemRepo{}
	stock := &apptest.Storage{Items: map[string]domain.Stock{
		cream: {Name: "Крем для рук", SellPrice: 20000, BuyPrice: 12000, Quantity: 16},
		oil:   {Name: "Олія для кутикули", SellPrice: 15000, BuyPrice: 9000, Quantity: 0},
	}}
	people := apptest.People{ByID: map[string]string{olena: "Олена Коваль"}}
	clock := func() time.Time { return now }
	svc := app.NewService(repo, apptest.Tx{Parts: []apptest.Snapshotter{repo, stock}}, people, stock, clock)
	mux := http.NewServeMux()
	saleshttp.Register(mux, svc, slog.New(slog.DiscardHandler), clock)
	kyiv, _ := time.LoadLocation("Europe/Kyiv")
	return &server{t: t, mux: mux, stock: stock, org: organization.Organization{ID: "org-a", Currency: "UAH", Location: kyiv}}
}

func (s *server) do(method, target, body string) response {
	s.t.Helper()
	req := httptest.NewRequestWithContext(organization.WithOrg(context.Background(), s.org), method, target, strings.NewReader(body))
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, req)
	b, _ := io.ReadAll(rec.Body)
	return response{status: rec.Code, body: string(b)}
}

func amount(t *testing.T, v any) float64 {
	t.Helper()
	m, ok := v.(map[string]any)
	if !ok || m["currency"] != "UAH" {
		t.Fatalf("amount = %v", v)
	}
	return m["amount"].(float64)
}

const creamSale = `{"personId":"person-olena","lines":[{"itemId":"item-cream","quantity":2}],"discount":{"kind":"percent","percent":10}}`

func TestCreateGetAndCancel(t *testing.T) {
	s := newServer(t)
	res := s.do("POST", "/api/sales", creamSale)
	if res.status != http.StatusCreated {
		t.Fatalf("create = %d %s", res.status, res.body)
	}
	sale := res.json(t)
	if amount(t, sale["subtotal"]) != 40000 || amount(t, sale["discountAmount"]) != 4000 || amount(t, sale["final"]) != 36000 ||
		amount(t, sale["cost"]) != 24000 || amount(t, sale["profit"]) != 12000 {
		t.Fatalf("amounts = %v", sale)
	}
	if sale["status"] != "completed" || sale["soldAt"] != "2026-05-13T12:00:00+03:00" || sale["cancelledAt"] != nil {
		t.Fatalf("sale = %v", sale)
	}
	if p := sale["person"].(map[string]any); p["id"] != olena || p["fullName"] != "Олена Коваль" {
		t.Fatalf("person = %v", p)
	}
	if d := sale["discount"].(map[string]any); d["kind"] != "percent" || d["percent"] != float64(10) {
		t.Fatalf("discount = %v", d)
	}
	lines := sale["lines"].([]any)
	line := lines[0].(map[string]any)
	if len(lines) != 1 || line["itemId"] != cream || line["itemName"] != "Крем для рук" || line["quantity"] != float64(2) ||
		amount(t, line["unitPrice"]) != 20000 || amount(t, line["final"]) != 36000 || amount(t, line["profit"]) != 12000 {
		t.Fatalf("lines = %v", lines)
	}
	if s.stock.Quantity(cream) != 14 {
		t.Fatalf("stock = %d", s.stock.Quantity(cream))
	}

	id := sale["id"].(string)
	if got := s.do("GET", "/api/sales/"+id, ""); got.status != http.StatusOK || got.json(t)["id"] != id {
		t.Fatalf("get = %d %s", got.status, got.body)
	}
	if got := s.do("GET", "/api/sales/nope", ""); got.status != http.StatusNotFound {
		t.Fatalf("get unknown = %d", got.status)
	}

	cancel := s.do("POST", "/api/sales/"+id+"/cancel", "")
	if cancel.status != http.StatusOK || cancel.json(t)["status"] != "cancelled" || cancel.json(t)["cancelledAt"] == nil {
		t.Fatalf("cancel = %d %s", cancel.status, cancel.body)
	}
	again := s.do("POST", "/api/sales/"+id+"/cancel", "")
	if again.status != http.StatusConflict || again.errorBody(t)["code"] != "sale_cancelled" {
		t.Fatalf("cancel again = %d %s", again.status, again.body)
	}
	if s.stock.Quantity(cream) != 16 {
		t.Fatalf("stock after cancel = %d", s.stock.Quantity(cream))
	}
}

func TestInsufficientStockListsItems(t *testing.T) {
	s := newServer(t)
	res := s.do("POST", "/api/sales", `{"personId":"person-olena","lines":[{"itemId":"item-cream","quantity":2},{"itemId":"item-oil","quantity":1}]}`)
	if res.status != http.StatusConflict {
		t.Fatalf("status = %d %s", res.status, res.body)
	}
	e := res.errorBody(t)
	items, _ := e["items"].([]any)
	if e["code"] != "insufficient_stock" || len(items) != 1 {
		t.Fatalf("error = %v", e)
	}
	if it := items[0].(map[string]any); it["itemId"] != oil || it["name"] != "Олія для кутикули" || it["available"] != float64(0) {
		t.Fatalf("item = %v", it)
	}
	if s.stock.Quantity(cream) != 16 {
		t.Fatalf("cream changed: %d", s.stock.Quantity(cream))
	}
}

func TestValidation(t *testing.T) {
	cases := map[string]struct {
		body string
		want map[string]string
	}{
		"no lines":         {`{"personId":"person-olena","lines":[]}`, map[string]string{"lines": "required"}},
		"no person":        {`{"lines":[{"itemId":"item-cream","quantity":1}]}`, map[string]string{"personId": "required"}},
		"unknown person":   {`{"personId":"x","lines":[{"itemId":"item-cream","quantity":1}]}`, map[string]string{"personId": "not_found"}},
		"future":           {`{"personId":"person-olena","soldAt":"2026-05-14T10:00:00+03:00","lines":[{"itemId":"item-cream","quantity":1}]}`, map[string]string{"soldAt": "future"}},
		"bad soldAt":       {`{"personId":"person-olena","soldAt":"tomorrow","lines":[{"itemId":"item-cream","quantity":1}]}`, map[string]string{"soldAt": "invalid"}},
		"bad quantity":     {`{"personId":"person-olena","lines":[{"itemId":"item-cream","quantity":"two"}]}`, map[string]string{"lines[0].quantity": "invalid"}},
		"zero quantity":    {`{"personId":"person-olena","lines":[{"itemId":"item-cream","quantity":0}]}`, map[string]string{"lines[0].quantity": "invalid"}},
		"negative price":   {`{"personId":"person-olena","lines":[{"itemId":"item-cream","quantity":1,"unitPrice":-1}]}`, map[string]string{"lines[0].unitPrice": "negative"}},
		"duplicate item":   {`{"personId":"person-olena","lines":[{"itemId":"item-cream","quantity":1},{"itemId":"item-cream","quantity":1}]}`, map[string]string{"lines[1].itemId": "duplicate"}},
		"discount > sum":   {`{"personId":"person-olena","lines":[{"itemId":"item-cream","quantity":1}],"discount":{"kind":"amount","amount":20001}}`, map[string]string{"discount": "too_large"}},
		"percent missing":  {`{"personId":"person-olena","lines":[{"itemId":"item-cream","quantity":1}],"discount":{"kind":"percent"}}`, map[string]string{"discount": "required"}},
		"unknown discount": {`{"personId":"person-olena","lines":[{"itemId":"item-cream","quantity":1}],"discount":{"kind":"gift"}}`, map[string]string{"discount": "invalid"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			s := newServer(t)
			res := s.do("POST", "/api/sales", tc.body)
			if res.status != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d %s", res.status, res.body)
			}
			got := res.fields(t)
			for f, c := range tc.want {
				if got[f] != c {
					t.Fatalf("fields = %v, want %v", got, tc.want)
				}
			}
		})
	}
}

func TestListWithTotals(t *testing.T) {
	s := newServer(t)
	for _, body := range []string{
		`{"personId":"person-olena","soldAt":"2026-05-02T10:00:00+03:00","lines":[{"itemId":"item-cream","quantity":1}],"discount":{"kind":"final_price","finalPrice":19000}}`,
		`{"personId":"person-olena","soldAt":"2026-05-05T10:00:00+03:00","lines":[{"itemId":"item-cream","quantity":1}]}`,
		`{"personId":"person-olena","soldAt":"2026-04-30T10:00:00+03:00","lines":[{"itemId":"item-cream","quantity":1}]}`,
	} {
		if res := s.do("POST", "/api/sales", body); res.status != http.StatusCreated {
			t.Fatalf("create = %d %s", res.status, res.body)
		}
	}
	res := s.do("GET", "/api/sales?period=month&date=2026-05-10", "")
	if res.status != http.StatusOK {
		t.Fatalf("list = %d %s", res.status, res.body)
	}
	body := res.json(t)
	items := body["items"].([]any)
	if len(items) != 2 || items[0].(map[string]any)["soldAt"] != "2026-05-05T10:00:00+03:00" {
		t.Fatalf("items = %v", items)
	}
	totals := body["totals"].(map[string]any)
	if totals["count"] != float64(2) || amount(t, totals["revenue"]) != 39000 || amount(t, totals["discount"]) != 1000 ||
		amount(t, totals["cost"]) != 24000 || amount(t, totals["profit"]) != 15000 {
		t.Fatalf("totals = %v", totals)
	}
	if p := body["period"].(map[string]any); p["period"] != "month" {
		t.Fatalf("period = %v", p)
	}
	if res := s.do("GET", "/api/sales?personId=someone-else", ""); res.status != http.StatusOK || len(res.json(t)["items"].([]any)) != 0 {
		t.Fatalf("person filter = %d %s", res.status, res.body)
	}
	if res := s.do("GET", "/api/sales?period=decade", ""); res.status != http.StatusUnprocessableEntity {
		t.Fatalf("bad period = %d", res.status)
	}
}

func TestNeedsAnOrganization(t *testing.T) {
	s := newServer(t)
	req := httptest.NewRequest("GET", "/api/sales", nil)
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d", rec.Code)
	}
}
