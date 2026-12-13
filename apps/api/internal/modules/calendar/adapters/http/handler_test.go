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

	calendarhttp "github.com/bostud/zapys/apps/api/internal/modules/calendar/adapters/http"
	"github.com/bostud/zapys/apps/api/internal/modules/calendar/app"
	"github.com/bostud/zapys/apps/api/internal/modules/calendar/app/apptest"
	"github.com/bostud/zapys/apps/api/internal/modules/calendar/domain"
	"github.com/bostud/zapys/apps/api/internal/modules/organization"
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

var (
	kyiv, _ = time.LoadLocation("Europe/Kyiv")
	// now is Wednesday 2026-05-13 12:00 in Kyiv.
	now = time.Date(2026, 5, 13, 12, 0, 0, 0, kyiv)
)

type server struct {
	t    *testing.T
	mux  *http.ServeMux
	org  organization.Organization
	repo *apptest.MemRepo
}

func newServer(t *testing.T) *server {
	t.Helper()
	repo := apptest.NewMemRepo()
	people := apptest.People{
		"olena": {Org: "org-a", Name: "Олена Коваль"},
		"marta": {Org: "org-a", Name: "Марта Лис", Archived: true},
	}
	services := apptest.Services{
		"man": {Org: "org-a", Name: "Манікюр", Active: true, Booking: app.Booking{Price: 60000, Duration: 90}},
		"old": {Org: "org-a", Name: "Стара", Booking: app.Booking{Price: 1, Duration: 5}},
	}
	clock := func() time.Time { return now }
	svc := app.NewService(repo, people, services, clock)
	mux := http.NewServeMux()
	calendarhttp.Register(mux, svc, slog.New(slog.DiscardHandler), clock)
	return &server{t: t, mux: mux, repo: repo, org: organization.Organization{ID: "org-a", Currency: "UAH", Location: kyiv}}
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
	res := s.do("POST", "/api/calendar/records", body)
	if res.status != http.StatusCreated {
		s.t.Fatalf("create = %d %s", res.status, res.body)
	}
	return res.json(s.t)
}

const manAt10 = `{"personId":"olena","serviceId":"man","startsAt":"2026-05-14T10:00:00+03:00"}`

func TestCreate(t *testing.T) {
	s := newServer(t)
	r := s.create(manAt10)
	price := r["price"].(map[string]any)
	if r["status"] != "scheduled" || r["personName"] != "Олена Коваль" || r["serviceName"] != "Манікюр" ||
		r["startsAt"] != "2026-05-14T10:00:00+03:00" || r["endsAt"] != "2026-05-14T11:30:00+03:00" ||
		r["durationMinutes"] != float64(90) || price["amount"] != float64(60000) || price["currency"] != "UAH" || r["note"] != "" {
		t.Fatalf("created = %v", r)
	}
	// Times come back in the organization's zone whatever the client sent.
	utc := s.create(`{"personId":"olena","serviceId":"man","startsAt":"2026-05-14T07:00:00Z","price":50000,"durationMinutes":60,"note":"знижка"}`)
	if utc["startsAt"] != "2026-05-14T10:00:00+03:00" || utc["price"].(map[string]any)["amount"] != float64(50000) || utc["note"] != "знижка" {
		t.Fatalf("own values = %v", utc)
	}
}

func TestCreate_Validation(t *testing.T) {
	s := newServer(t)
	cases := map[string]map[string]string{
		`{"personId":"marta","serviceId":"man","startsAt":"2026-05-14T10:00:00+03:00"}`:                       {"personId": "not_found"},
		`{"personId":"olena","serviceId":"old","startsAt":"2026-05-14T10:00:00+03:00"}`:                       {"serviceId": "not_found"},
		`{"personId":"olena","serviceId":"man","startsAt":"tomorrow"}`:                                        {"startsAt": "invalid"},
		`{"personId":"olena","serviceId":"man"}`:                                                              {"startsAt": "required"},
		`{"personId":"olena","serviceId":"man","startsAt":"2026-05-14T10:00:00+03:00","durationMinutes":7}`:   {"durationMinutes": "invalid"},
		`{"personId":"olena","serviceId":"man","startsAt":"2026-05-14T10:00:00+03:00","durationMinutes":"x"}`: {"durationMinutes": "invalid"},
		`{"personId":"olena","serviceId":"man","startsAt":"2026-05-14T10:00:00+03:00","price":-1}`:            {"price": "negative"},
	}
	for body, want := range cases {
		res := s.do("POST", "/api/calendar/records", body)
		if res.status != http.StatusUnprocessableEntity {
			t.Errorf("%s = %d %s", body, res.status, res.body)
			continue
		}
		got := res.fields(t)
		for f, code := range want {
			if got[f] != code {
				t.Errorf("%s: %s = %q (%v)", body, f, got[f], got)
			}
		}
	}
}

func TestOverlappingRecordsAreAllowed(t *testing.T) {
	s := newServer(t)
	s.create(manAt10)
	s.create(manAt10)
	if len(s.repo.Records) != 2 {
		t.Fatalf("records = %d", len(s.repo.Records))
	}
}

func TestListRange(t *testing.T) {
	s := newServer(t)
	s.create(manAt10)
	s.create(`{"personId":"olena","serviceId":"man","startsAt":"2026-07-01T10:00:00+03:00"}`)
	res := s.do("GET", "/api/calendar/records?from=2026-04-27T00:00:00%2B03:00&to=2026-06-08T00:00:00%2B03:00", "")
	if res.status != http.StatusOK {
		t.Fatalf("list = %d %s", res.status, res.body)
	}
	items := res.json(t)["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["serviceName"] != "Манікюр" {
		t.Fatalf("items = %v", items)
	}
}

func TestListRange_Invalid(t *testing.T) {
	s := newServer(t)
	cases := map[string]map[string]string{
		"/api/calendar/records?from=2026-05-01T00:00:00Z&to=2026-07-30T00:00:00Z": {"to": "too_long"},
		"/api/calendar/records?from=yesterday&to=2026-05-02T00:00:00Z":            {"from": "invalid"},
		"/api/calendar/records": {"from": "required", "to": "required"},
	}
	for target, want := range cases {
		res := s.do("GET", target, "")
		if res.status != http.StatusUnprocessableEntity {
			t.Errorf("%s = %d %s", target, res.status, res.body)
			continue
		}
		got := res.fields(t)
		for f, code := range want {
			if got[f] != code {
				t.Errorf("%s: %s = %q (%v)", target, f, got[f], got)
			}
		}
	}
}

func TestUpdateCancelRestoreDelete(t *testing.T) {
	s := newServer(t)
	id := s.create(manAt10)["id"].(string)
	path := "/api/calendar/records/" + id

	res := s.do("PATCH", path, `{"startsAt":"2026-05-14T12:00:00+03:00","note":"перенесено"}`)
	if res.status != http.StatusOK || res.json(t)["startsAt"] != "2026-05-14T12:00:00+03:00" || res.json(t)["note"] != "перенесено" {
		t.Fatalf("patch = %d %s", res.status, res.body)
	}
	if res := s.do("PATCH", path, `{"serviceId":"old"}`); res.status != http.StatusUnprocessableEntity || res.fields(t)["serviceId"] != "not_found" {
		t.Fatalf("patch to inactive = %d %s", res.status, res.body)
	}
	if res := s.do("PATCH", path, `{"price":null}`); res.status != http.StatusUnprocessableEntity || res.fields(t)["price"] != "required" {
		t.Fatalf("null price = %d %s", res.status, res.body)
	}
	if res := s.do("POST", path+"/cancel", ""); res.status != http.StatusOK || res.json(t)["status"] != "cancelled" {
		t.Fatalf("cancel = %d %s", res.status, res.body)
	}
	if res := s.do("POST", path+"/cancel", ""); res.status != http.StatusConflict || res.code(t) != "invalid_status" {
		t.Fatalf("cancel twice = %d %s", res.status, res.body)
	}
	if res := s.do("POST", path+"/restore", ""); res.status != http.StatusOK || res.json(t)["status"] != "scheduled" {
		t.Fatalf("restore = %d %s", res.status, res.body)
	}
	if res := s.as("org-b").do("DELETE", path, ""); res.status != http.StatusNotFound || res.code(t) != "not_found" {
		t.Fatalf("delete from B = %d %s", res.status, res.body)
	}
	if res := s.do("DELETE", path, ""); res.status != http.StatusNoContent {
		t.Fatalf("delete = %d %s", res.status, res.body)
	}
	if res := s.do("PATCH", path, `{"note":"x"}`); res.status != http.StatusNotFound {
		t.Fatalf("patch deleted = %d %s", res.status, res.body)
	}
}

func TestComparison(t *testing.T) {
	s := newServer(t)
	s.repo.Aggregates = app.Aggregates{
		A: app.PeriodAggregate{Metrics: domain.Metrics{Records: 12, People: 9, Revenue: 1200000, Cancelled: 1},
			ByService: map[domain.ServiceID]app.Totals{"man": {Records: 12, Revenue: 1200000}}},
		B: app.PeriodAggregate{Metrics: domain.Metrics{Records: 10, People: 9, Revenue: 1000000},
			ByService: map[domain.ServiceID]app.Totals{"man": {Records: 8, Revenue: 800000}, "old": {Records: 2, Revenue: 200000}}},
	}
	res := s.do("GET", "/api/calendar/comparison?period=week&sameElapsed=false", "")
	if res.status != http.StatusOK {
		t.Fatalf("comparison = %d %s", res.status, res.body)
	}
	c := res.json(t)
	a, b := c["a"].(map[string]any), c["b"].(map[string]any)
	if c["period"] != "week" || c["sameElapsed"] != false ||
		a["from"] != "2026-05-11T00:00:00+03:00" || a["to"] != "2026-05-18T00:00:00+03:00" ||
		b["from"] != "2026-05-04T00:00:00+03:00" || b["to"] != "2026-05-11T00:00:00+03:00" {
		t.Fatalf("ranges = %v", c)
	}
	am := a["metrics"].(map[string]any)
	if am["records"] != float64(12) || am["revenue"].(map[string]any)["amount"] != float64(1200000) ||
		am["averageCheck"].(map[string]any)["amount"] != float64(100000) || am["cancelled"] != float64(1) {
		t.Fatalf("A metrics = %v", am)
	}
	diff := c["diff"].(map[string]any)
	rev := diff["revenue"].(map[string]any)
	if rev["abs"].(map[string]any)["amount"] != float64(200000) || rev["percent"] != float64(20) {
		t.Fatalf("revenue diff = %v", rev)
	}
	if diff["cancelled"].(map[string]any)["percent"] != nil {
		t.Fatalf("percent of zero base = %v", diff["cancelled"])
	}
	services := c["services"].([]any)
	old := services[1].(map[string]any)
	if old["name"] != "Стара" || old["a"].(map[string]any)["records"] != float64(0) ||
		old["b"].(map[string]any)["revenue"].(map[string]any)["amount"] != float64(200000) {
		t.Fatalf("services = %v", services)
	}
}

func TestComparison_ChosenPeriodsAndSameElapsed(t *testing.T) {
	s := newServer(t)
	res := s.do("GET", "/api/calendar/comparison?period=month&a=2026-05-20&b=2025-05-03", "")
	c := res.json(t)
	if c["sameElapsed"] != true || c["a"].(map[string]any)["to"] != "2026-05-13T12:00:00+03:00" ||
		c["b"].(map[string]any)["from"] != "2025-05-01T00:00:00+03:00" || c["b"].(map[string]any)["to"] != "2025-05-13T12:00:00+03:00" {
		t.Fatalf("same elapsed by default = %v", c)
	}
	if !s.repo.AskedA.To.Equal(now) {
		t.Fatalf("asked A to %v", s.repo.AskedA.To)
	}
}

func TestComparison_Invalid(t *testing.T) {
	s := newServer(t)
	for target, field := range map[string]string{
		"/api/calendar/comparison?period=week&a=2026-13-01": "a",
		"/api/calendar/comparison?period=week&b=nope":       "b",
		"/api/calendar/comparison?period=quarter":           "period",
		"/api/calendar/comparison?sameElapsed=maybe":        "sameElapsed",
	} {
		res := s.do("GET", target, "")
		if res.status != http.StatusUnprocessableEntity || res.fields(t)[field] != "invalid" {
			t.Errorf("%s = %d %s", target, res.status, res.body)
		}
	}
}

func TestOrganizationComesFromContextOnly(t *testing.T) {
	s := newServer(t)
	s.create(`{"personId":"olena","serviceId":"man","startsAt":"2026-05-14T10:00:00+03:00","organizationId":"org-b"}`)
	res := s.as("org-b").do("GET", "/api/calendar/records?from=2026-05-11T00:00:00Z&to=2026-05-18T00:00:00Z", "")
	if items := res.json(t)["items"].([]any); len(items) != 0 {
		t.Fatalf("B sees %v", items)
	}
}
