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
	serviceshttp "github.com/bostud/zapys/apps/api/internal/modules/services/adapters/http"
	"github.com/bostud/zapys/apps/api/internal/modules/services/app"
	"github.com/bostud/zapys/apps/api/internal/modules/services/app/apptest"
	"github.com/bostud/zapys/apps/api/internal/modules/services/domain"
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

func (r response) fields(t *testing.T) map[string]string {
	t.Helper()
	e, _ := r.json(t)["error"].(map[string]any)
	list, _ := e["fields"].([]any)
	out := map[string]string{}
	for _, f := range list {
		m := f.(map[string]any)
		out[m["field"].(string)] = m["code"].(string)
	}
	return out
}

func (r response) code(t *testing.T) string {
	t.Helper()
	e, _ := r.json(t)["error"].(map[string]any)
	c, _ := e["code"].(string)
	return c
}

type server struct {
	t     *testing.T
	mux   *http.ServeMux
	org   organization.Organization
	usage *apptest.Usage
}

// now is Thursday 2026-05-14 15:00 in Kyiv.
var now = time.Date(2026, 5, 14, 12, 0, 0, 0, time.UTC)

func newServer(t *testing.T) *server {
	t.Helper()
	usage := &apptest.Usage{ByID: map[domain.ID]app.Usage{}}
	svc := app.NewService(apptest.NewMemRepo())
	svc.SetUsageSource(usage)
	mux := http.NewServeMux()
	serviceshttp.Register(mux, svc, slog.New(slog.DiscardHandler), func() time.Time { return now })
	kyiv, _ := time.LoadLocation("Europe/Kyiv")
	return &server{t: t, mux: mux, usage: usage, org: organization.Organization{ID: "org-a", Currency: "UAH", Location: kyiv}}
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
	res := s.do("POST", "/api/services", body)
	if res.status != http.StatusCreated {
		s.t.Fatalf("create = %d %s", res.status, res.body)
	}
	return res.json(s.t)
}

func items(t *testing.T, res response) []map[string]any {
	t.Helper()
	if res.status != http.StatusOK {
		t.Fatalf("list = %d %s", res.status, res.body)
	}
	raw := res.json(t)["items"].([]any)
	out := make([]map[string]any, len(raw))
	for i, v := range raw {
		out[i] = v.(map[string]any)
	}
	return out
}

func TestCreateAndGet(t *testing.T) {
	s := newServer(t)
	man := s.create(`{"name":"Манікюр","price":60000,"durationMinutes":90}`)
	price := man["price"].(map[string]any)
	if man["name"] != "Манікюр" || price["amount"] != float64(60000) || price["currency"] != "UAH" ||
		man["durationMinutes"] != float64(90) || man["active"] != true {
		t.Fatalf("created = %v", man)
	}
	res := s.do("GET", "/api/services/"+man["id"].(string), "")
	if res.status != http.StatusOK || res.json(t)["name"] != "Манікюр" {
		t.Fatalf("get = %d %s", res.status, res.body)
	}
}

func TestCreate_Validation(t *testing.T) {
	s := newServer(t)
	cases := map[string]map[string]string{
		`{"name":"A","price":100,"durationMinutes":7}`:   {"durationMinutes": "invalid"},
		`{"name":"","price":100,"durationMinutes":30}`:   {"name": "required"},
		`{"name":"A","price":-1,"durationMinutes":30}`:   {"price": "negative"},
		`{"name":"A","price":1.5,"durationMinutes":30}`:  {"price": "invalid"},
		`{"name":"A","durationMinutes":30}`:              {"price": "required"},
		`{"name":"A","price":100}`:                       {"durationMinutes": "required"},
		`{"name":"A","price":100,"durationMinutes":"x"}`: {"durationMinutes": "invalid"},
	}
	for body, want := range cases {
		res := s.do("POST", "/api/services", body)
		if res.status != http.StatusUnprocessableEntity {
			t.Errorf("%s = %d %s", body, res.status, res.body)
			continue
		}
		got := res.fields(t)
		for f, code := range want {
			if got[f] != code {
				t.Errorf("%s: %s = %q, want %q (%v)", body, f, got[f], code, got)
			}
		}
	}
}

func TestCreate_DuplicateName(t *testing.T) {
	s := newServer(t)
	s.create(`{"name":"Манікюр","price":60000,"durationMinutes":90}`)
	res := s.do("POST", "/api/services", `{"name":" манікюр ","price":1,"durationMinutes":5}`)
	if res.status != http.StatusConflict || res.code(t) != "service_name_taken" {
		t.Fatalf("duplicate = %d %s", res.status, res.body)
	}
}

func TestUpdate(t *testing.T) {
	s := newServer(t)
	man := s.create(`{"name":"Манікюр","price":60000,"durationMinutes":90}`)
	id := man["id"].(string)
	res := s.do("PATCH", "/api/services/"+id, `{"price":65000}`)
	if res.status != http.StatusOK {
		t.Fatalf("patch = %d %s", res.status, res.body)
	}
	got := res.json(t)
	if got["price"].(map[string]any)["amount"] != float64(65000) || got["name"] != "Манікюр" || got["durationMinutes"] != float64(90) {
		t.Fatalf("patched = %v", got)
	}
	if res := s.do("PATCH", "/api/services/"+id, `{"durationMinutes":3}`); res.status != http.StatusUnprocessableEntity ||
		res.fields(t)["durationMinutes"] != "invalid" {
		t.Fatalf("bad patch = %d %s", res.status, res.body)
	}
	if res := s.do("PATCH", "/api/services/"+id, `{"price":null}`); res.status != http.StatusUnprocessableEntity ||
		res.fields(t)["price"] != "required" {
		t.Fatalf("null price = %d %s", res.status, res.body)
	}
	s.create(`{"name":"Педикюр","price":1,"durationMinutes":5}`)
	if res := s.do("PATCH", "/api/services/"+id, `{"name":"педикюр"}`); res.status != http.StatusConflict {
		t.Fatalf("rename to taken = %d %s", res.status, res.body)
	}
}

func TestDeactivateActivate(t *testing.T) {
	s := newServer(t)
	id := s.create(`{"name":"Педикюр","price":70000,"durationMinutes":60}`)["id"].(string)
	if res := s.do("POST", "/api/services/"+id+"/deactivate", ""); res.status != http.StatusOK || res.json(t)["active"] != false {
		t.Fatalf("deactivate = %d %s", res.status, res.body)
	}
	if got := items(t, s.do("GET", "/api/services", "")); len(got) != 0 {
		t.Fatalf("active list = %v", got)
	}
	all := items(t, s.do("GET", "/api/services?active=false", ""))
	if len(all) != 1 || all[0]["active"] != false {
		t.Fatalf("all = %v", all)
	}
	if res := s.do("POST", "/api/services/"+id+"/activate", ""); res.status != http.StatusOK || res.json(t)["active"] != true {
		t.Fatalf("activate = %d %s", res.status, res.body)
	}
}

func TestList_PeriodAndUsage(t *testing.T) {
	s := newServer(t)
	man := s.create(`{"name":"Манікюр","price":60000,"durationMinutes":90}`)
	s.create(`{"name":"Педикюр","price":70000,"durationMinutes":60}`)
	last := time.Date(2026, 4, 30, 21, 30, 0, 0, time.UTC) // 1 May 00:30 in Kyiv
	s.usage.ByID[domain.ID(man["id"].(string))] = app.Usage{Count: 5, LastUsedAt: &last}

	res := s.do("GET", "/api/services?period=month&date=2026-05-20", "")
	list := items(t, res)
	period := res.json(t)["period"].(map[string]any)
	if period["period"] != "month" || period["from"] != "2026-05-01T00:00:00+03:00" || period["to"] != "2026-06-01T00:00:00+03:00" {
		t.Fatalf("period = %v", period)
	}
	if want := time.Date(2026, 4, 30, 21, 0, 0, 0, time.UTC); !s.usage.Asked.From.Equal(want) {
		t.Fatalf("usage asked from %v", s.usage.Asked.From)
	}
	u0 := list[0]["usage"].(map[string]any)
	if list[0]["name"] != "Манікюр" || u0["count"] != float64(5) || u0["lastUsedDate"] != "2026-05-01" || u0["mostPopular"] != true {
		t.Fatalf("Манікюр = %v", list[0])
	}
	u1 := list[1]["usage"].(map[string]any)
	if u1["count"] != float64(0) || u1["lastUsedDate"] != nil || u1["mostPopular"] != false {
		t.Fatalf("Педикюр = %v", list[1])
	}
}

func TestList_DefaultsToCurrentMonth(t *testing.T) {
	s := newServer(t)
	res := s.do("GET", "/api/services", "")
	period := res.json(t)["period"].(map[string]any)
	if period["period"] != "month" || period["from"] != "2026-05-01T00:00:00+03:00" {
		t.Fatalf("period = %v", period)
	}
}

func TestList_InvalidQuery(t *testing.T) {
	s := newServer(t)
	for target, field := range map[string]string{
		"/api/services?period=decade":            "period",
		"/api/services?period=week&date=2026-13": "date",
		"/api/services?active=maybe":             "active",
	} {
		res := s.do("GET", target, "")
		if res.status != http.StatusUnprocessableEntity || res.fields(t)[field] != "invalid" {
			t.Errorf("%s = %d %s", target, res.status, res.body)
		}
	}
}

func TestOtherOrganization(t *testing.T) {
	s := newServer(t)
	id := s.create(`{"name":"Манікюр","price":60000,"durationMinutes":90}`)["id"].(string)
	b := s.as("org-b")
	for _, req := range [][2]string{
		{"GET", "/api/services/" + id},
		{"PATCH", "/api/services/" + id},
		{"POST", "/api/services/" + id + "/deactivate"},
	} {
		body := ""
		if req[0] == "PATCH" {
			body = `{"price":1}`
		}
		if res := b.do(req[0], req[1], body); res.status != http.StatusNotFound || res.code(t) != "not_found" {
			t.Errorf("%s %s = %d %s", req[0], req[1], res.status, res.body)
		}
	}
	if got := items(t, b.do("GET", "/api/services?active=false", "")); len(got) != 0 {
		t.Errorf("list from B = %v", got)
	}
	// Same name in another organization is fine.
	b.create(`{"name":"Манікюр","price":1,"durationMinutes":5}`)
}

func TestOrganizationComesFromContextOnly(t *testing.T) {
	s := newServer(t)
	s.create(`{"name":"Манікюр","price":60000,"durationMinutes":90,"organizationId":"org-b"}`)
	if got := items(t, s.as("org-b").do("GET", "/api/services", "")); len(got) != 0 {
		t.Fatalf("body organizationId was used: %v", got)
	}
}
