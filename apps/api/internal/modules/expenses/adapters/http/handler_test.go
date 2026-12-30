package http_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	expenseshttp "github.com/bostud/zapys/apps/api/internal/modules/expenses/adapters/http"
	"github.com/bostud/zapys/apps/api/internal/modules/expenses/app"
	"github.com/bostud/zapys/apps/api/internal/modules/expenses/app/apptest"
	"github.com/bostud/zapys/apps/api/internal/modules/organization"
)

type response struct {
	t      *testing.T
	status int
	body   string
}

func (r response) json() map[string]any {
	r.t.Helper()
	var v map[string]any
	if err := json.Unmarshal([]byte(r.body), &v); err != nil {
		r.t.Fatalf("body %q: %v", r.body, err)
	}
	return v
}

func (r response) fields() map[string]string {
	r.t.Helper()
	e, _ := r.json()["error"].(map[string]any)
	list, _ := e["fields"].([]any)
	out := map[string]string{}
	for _, f := range list {
		m := f.(map[string]any)
		out[m["field"].(string)] = m["code"].(string)
	}
	return out
}

// now is Thursday 2026-05-14 15:00 in Kyiv.
var now = time.Date(2026, 5, 14, 12, 0, 0, 0, time.UTC)

type server struct {
	t   *testing.T
	mux *http.ServeMux
	org organization.Organization
}

func newServer(t *testing.T) *server {
	t.Helper()
	clock := func() time.Time { return now }
	mux := http.NewServeMux()
	expenseshttp.Register(mux, app.NewService(apptest.NewMemRepo(), clock), slog.New(slog.DiscardHandler))
	kyiv, _ := time.LoadLocation("Europe/Kyiv")
	return &server{t: t, mux: mux, org: organization.Organization{ID: "org-a", Currency: "UAH", Location: kyiv}}
}

func (s *server) as(id string) *server {
	c := *s
	c.org.ID = id
	return &c
}

func (s *server) do(method, target, body string) response {
	s.t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req = req.WithContext(organization.WithOrg(context.Background(), s.org))
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, req)
	return response{t: s.t, status: rec.Code, body: rec.Body.String()}
}

func (s *server) create(body string) string {
	s.t.Helper()
	res := s.do("POST", "/api/expenses", body)
	if res.status != http.StatusCreated {
		s.t.Fatalf("create = %d %s", res.status, res.body)
	}
	return res.json()["id"].(string)
}

func TestCreateGetPatchDelete(t *testing.T) {
	s := newServer(t)
	res := s.do("POST", "/api/expenses", `{"spentOn":"2026-05-10","amount":125050,"purpose":"Оренда кабінету","organizationId":"org-b"}`)
	if res.status != http.StatusCreated {
		t.Fatalf("create = %d %s", res.status, res.body)
	}
	x := res.json()
	amount := x["amount"].(map[string]any)
	if x["spentOn"] != "2026-05-10" || amount["amount"] != float64(125050) || amount["currency"] != "UAH" || x["purpose"] != "Оренда кабінету" {
		t.Fatalf("created = %v", x)
	}
	url := "/api/expenses/" + x["id"].(string)
	// The organization comes from the session only.
	if got := s.as("org-b").do("GET", url, ""); got.status != http.StatusNotFound {
		t.Fatalf("other organization = %d", got.status)
	}
	if got := s.do("PATCH", url, `{"amount":35000}`); got.status != http.StatusOK || got.json()["purpose"] != "Оренда кабінету" || got.json()["amount"].(map[string]any)["amount"] != float64(35000) {
		t.Fatalf("patch = %d %s", got.status, got.body)
	}
	if got := s.do("PATCH", url, `{"spentOn":null}`); got.status != http.StatusUnprocessableEntity || got.fields()["spentOn"] != "required" {
		t.Fatalf("null date = %d %s", got.status, got.body)
	}
	if got := s.do("DELETE", url, ""); got.status != http.StatusNoContent || got.body != "" {
		t.Fatalf("delete = %d %s", got.status, got.body)
	}
	for _, m := range []string{"GET", "PATCH", "DELETE"} {
		if got := s.do(m, url, `{"amount":1}`); got.status != http.StatusNotFound || !strings.Contains(got.body, `"not_found"`) {
			t.Errorf("%s deleted = %d %s", m, got.status, got.body)
		}
	}
}

func TestCreate_Validation(t *testing.T) {
	s := newServer(t)
	cases := []struct{ body, field, code string }{
		{`{"spentOn":"2026-05-10","amount":0,"purpose":"x"}`, "amount", "not_positive"},
		{`{"spentOn":"2026-05-10","amount":-5,"purpose":"x"}`, "amount", "negative"},
		{`{"spentOn":"2026-05-10","amount":1.5,"purpose":"x"}`, "amount", "invalid"},
		{`{"spentOn":"2026-05-10","purpose":"x"}`, "amount", "required"},
		{`{"spentOn":"2026-05-10","amount":1,"purpose":"  "}`, "purpose", "required"},
		{`{"spentOn":"2026-05-15","amount":1,"purpose":"x"}`, "spentOn", "future"},
		{`{"spentOn":"15.05.2026","amount":1,"purpose":"x"}`, "spentOn", "invalid"},
	}
	for _, tc := range cases {
		res := s.do("POST", "/api/expenses", tc.body)
		if res.status != http.StatusUnprocessableEntity || res.fields()[tc.field] != tc.code {
			t.Errorf("%s = %d %s", tc.body, res.status, res.body)
		}
	}
}

func TestList(t *testing.T) {
	s := newServer(t)
	s.create(`{"spentOn":"2026-05-10","amount":500000,"purpose":"Оренда"}`)
	s.create(`{"spentOn":"2026-04-10","amount":500000,"purpose":"Оренда"}`)
	s.create(`{"spentOn":"2026-05-11","amount":30000,"purpose":"Оренда залу"}`)

	got := s.do("GET", "/api/expenses?from=2026-05-01&to=2026-05-31&minAmount=100000&q=%D0%BE%D1%80%D0%B5%D0%BD%D0%B4%D0%B0", "").json()
	items := got["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["spentOn"] != "2026-05-10" || got["total"] != float64(1) ||
		got["totalAmount"].(map[string]any)["amount"] != float64(500000) || got["page"] != float64(1) || got["pageSize"] != float64(20) {
		t.Fatalf("filtered = %v", got)
	}
	got = s.do("GET", "/api/expenses?page=2&pageSize=2", "").json()
	if len(got["items"].([]any)) != 1 || got["total"] != float64(3) || got["page"] != float64(2) {
		t.Fatalf("second page = %v", got)
	}
	got = s.as("org-b").do("GET", "/api/expenses", "").json()
	if items, ok := got["items"].([]any); !ok || len(items) != 0 || got["total"] != float64(0) {
		t.Fatalf("other organization = %v", got)
	}
}

func TestList_Validation(t *testing.T) {
	s := newServer(t)
	for query, field := range map[string]string{
		"from=2026-05-12&to=2026-05-10": "from",
		"from=x":                        "from",
		"to=2026-02-30":                 "to",
		"minAmount=500&maxAmount=100":   "minAmount",
		"minAmount=1.5":                 "minAmount",
		"maxAmount=-1":                  "maxAmount",
		"page=0":                        "page",
		"pageSize=101":                  "pageSize",
	} {
		res := s.do("GET", "/api/expenses?"+query, "")
		if res.status != http.StatusUnprocessableEntity || res.fields()[field] != "invalid" {
			t.Errorf("%s = %d %s", query, res.status, res.body)
		}
	}
}

func TestWithoutOrganization(t *testing.T) {
	s := newServer(t)
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/expenses", nil))
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "organization_required") {
		t.Fatalf("no organization = %d %s", rec.Code, rec.Body.String())
	}
}
