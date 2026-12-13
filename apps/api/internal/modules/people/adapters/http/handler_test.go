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
	peoplehttp "github.com/bostud/zapys/apps/api/internal/modules/people/adapters/http"
	"github.com/bostud/zapys/apps/api/internal/modules/people/adapters/phone"
	"github.com/bostud/zapys/apps/api/internal/modules/people/app"
	"github.com/bostud/zapys/apps/api/internal/modules/people/domain"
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
	t   *testing.T
	mux *http.ServeMux
	org organization.Organization
}

func newServer(t *testing.T, visits app.VisitActivitySource) *server {
	t.Helper()
	return newServerWithSales(t, visits, app.NoSales{})
}

func newServerWithSales(t *testing.T, visits app.VisitActivitySource, sales app.SaleActivitySource) *server {
	t.Helper()
	repo := newMemRepo()
	svc := app.NewService(repo, phone.Normalize, visits, sales)
	mux := http.NewServeMux()
	peoplehttp.Register(mux, svc, slog.New(slog.DiscardHandler))
	kyiv, _ := time.LoadLocation("Europe/Kyiv")
	return &server{t: t, mux: mux, org: organization.Organization{ID: "org-a", Currency: "UAH", Location: kyiv}}
}

func (s *server) as(org organization.Organization) *server {
	return &server{t: s.t, mux: s.mux, org: org}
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
	res := s.do("POST", "/api/people", body)
	if res.status != http.StatusCreated {
		s.t.Fatalf("create = %d %s", res.status, res.body)
	}
	return res.json(s.t)
}

func TestCreateAndGet(t *testing.T) {
	s := newServer(t, app.NoVisits{})
	olena := s.create(`{"fullName":"Олена Коваль","phone":"+380 (67) 123-45-67","socialLinks":["https://instagram.com/olena.k"],"organizationId":"org-b"}`)
	if olena["phone"] != "+380671234567" || olena["archived"] != false || olena["referredById"] != nil {
		t.Fatalf("created = %v", olena)
	}
	links := olena["socialLinks"].([]any)
	if len(links) != 1 || links[0].(map[string]any)["platform"] != "instagram" {
		t.Fatalf("links = %v", links)
	}

	irina := s.create(`{"fullName":"Ірина Бойко","referredById":"` + olena["id"].(string) + `"}`)

	res := s.do("GET", "/api/people/"+irina["id"].(string), "")
	card := res.json(t)
	if res.status != http.StatusOK {
		t.Fatalf("get = %d %s", res.status, res.body)
	}
	if ref := card["referredBy"].(map[string]any); ref["fullName"] != "Олена Коваль" {
		t.Fatalf("referredBy = %v", card["referredBy"])
	}
	activity := card["activity"].(map[string]any)
	for _, k := range []string{"totalServices", "totalSales", "totalVisits"} {
		if activity[k] != float64(0) {
			t.Errorf("%s = %v", k, activity[k])
		}
	}
	for _, k := range []string{"lastService", "lastVisitDate", "lastSale"} {
		if v, ok := activity[k]; !ok || v != nil {
			t.Errorf("%s = %v (present %v)", k, v, ok)
		}
	}

	card = s.do("GET", "/api/people/"+olena["id"].(string), "").json(t)
	refs := card["referrals"].([]any)
	if len(refs) != 1 || refs[0].(map[string]any)["fullName"] != "Ірина Бойко" {
		t.Fatalf("referrals = %v", refs)
	}
}

func TestActivityDatesUseTheOrganizationZone(t *testing.T) {
	at := time.Date(2026, 3, 20, 22, 30, 0, 0, time.UTC) // 21 March 00:30 in Kyiv
	var src fixedVisits = func(id domain.ID) app.VisitActivity {
		return app.VisitActivity{LastService: &app.Event{ID: "v1", Name: "Стрижка", At: at}, LastVisit: &at, TotalServices: 3, TotalVisits: 2}
	}
	s := newServer(t, src)
	p := s.create(`{"fullName":"Олена"}`)
	a := s.do("GET", "/api/people/"+p["id"].(string), "").json(t)["activity"].(map[string]any)
	if a["lastVisitDate"] != "2026-03-21" || a["totalServices"] != float64(3) {
		t.Fatalf("activity = %v", a)
	}
	if ls := a["lastService"].(map[string]any); ls["name"] != "Стрижка" || ls["date"] != "2026-03-21T00:30:00+02:00" {
		t.Fatalf("lastService = %v", ls)
	}
}

type fixedSales func(domain.ID) app.SaleActivity

func (f fixedSales) ForPeople(_ context.Context, _ domain.OrgID, ids []domain.ID) (map[domain.ID]app.SaleActivity, error) {
	out := map[domain.ID]app.SaleActivity{}
	for _, id := range ids {
		out[id] = f(id)
	}
	return out, nil
}

func TestLastSaleHasItsAmount(t *testing.T) {
	at := time.Date(2026, 5, 10, 9, 0, 0, 0, time.UTC)
	final := int64(49500)
	var src fixedSales = func(domain.ID) app.SaleActivity {
		return app.SaleActivity{LastSale: &app.Event{ID: "s1", At: at, Amount: &final}, TotalSales: 2}
	}
	s := newServerWithSales(t, app.NoVisits{}, src)
	p := s.create(`{"fullName":"Олена"}`)
	a := s.do("GET", "/api/people/"+p["id"].(string), "").json(t)["activity"].(map[string]any)
	ls, _ := a["lastSale"].(map[string]any)
	amount, _ := ls["amount"].(map[string]any)
	if a["totalSales"] != float64(2) || ls["date"] != "2026-05-10T12:00:00+03:00" || amount["amount"] != float64(49500) || amount["currency"] != "UAH" {
		t.Fatalf("activity = %v", a)
	}
}

func TestValidation(t *testing.T) {
	s := newServer(t, app.NoVisits{})
	cases := map[string]struct {
		body string
		want map[string]string
	}{
		"empty name":       {`{"fullName":"  "}`, map[string]string{"fullName": "required"}},
		"bad phone":        {`{"fullName":"А","phone":"+380 12"}`, map[string]string{"phone": "invalid"}},
		"javascript link":  {`{"fullName":"А","socialLinks":["javascript:alert(1)"]}`, map[string]string{"socialLinks.0": "invalid"}},
		"unknown referrer": {`{"fullName":"А","referredById":"5f0c3a1e-0000-4000-8000-000000000000"}`, map[string]string{"referredById": "not_found"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			res := s.do("POST", "/api/people", tc.body)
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

func TestPatch(t *testing.T) {
	s := newServer(t, app.NoVisits{})
	p := s.create(`{"fullName":"Олена","phone":"+380671234567"}`)
	id := p["id"].(string)

	res := s.do("PATCH", "/api/people/"+id, `{"phone":"+380 50 000 00 00"}`)
	if got := res.json(t); res.status != http.StatusOK || got["phone"] != "+380500000000" || got["fullName"] != "Олена" {
		t.Fatalf("patch = %d %s", res.status, res.body)
	}
	res = s.do("PATCH", "/api/people/"+id, `{"phone":null}`)
	if got := res.json(t); got["phone"] != nil {
		t.Fatalf("clear phone = %s", res.body)
	}
	res = s.do("PATCH", "/api/people/"+id, `{"referredById":"`+id+`"}`)
	if res.status != http.StatusUnprocessableEntity || res.fields(t)["referredById"] != "self" {
		t.Fatalf("self referral = %d %s", res.status, res.body)
	}
	if res := s.do("PATCH", "/api/people/5f0c3a1e-0000-4000-8000-000000000000", `{"fullName":"x"}`); res.status != http.StatusNotFound || res.code(t) != "not_found" {
		t.Fatalf("missing = %d %s", res.status, res.body)
	}
}

func TestArchiveRestoreAndList(t *testing.T) {
	s := newServer(t, app.NoVisits{})
	olena := s.create(`{"fullName":"Олена Коваль","phone":"+380671234567"}`)
	s.create(`{"fullName":"Ірина Бойко"}`)

	res := s.do("POST", "/api/people/"+olena["id"].(string)+"/archive", "")
	if res.status != http.StatusOK || res.json(t)["archived"] != true {
		t.Fatalf("archive = %d %s", res.status, res.body)
	}
	list := s.do("GET", "/api/people", "").json(t)
	if items := list["items"].([]any); len(items) != 1 || items[0].(map[string]any)["fullName"] != "Ірина Бойко" {
		t.Fatalf("list = %v", list)
	}
	list = s.do("GET", "/api/people?archived=true", "").json(t)
	if items := list["items"].([]any); len(items) != 1 {
		t.Fatalf("archived list = %v", list)
	}
	res = s.do("POST", "/api/people/"+olena["id"].(string)+"/restore", "")
	if res.json(t)["archived"] != false {
		t.Fatalf("restore = %s", res.body)
	}
	list = s.do("GET", "/api/people?q=%D0%BA%D0%BE%D0%B2%D0%B0", "").json(t) // "кова"
	if items := list["items"].([]any); len(items) != 1 || items[0].(map[string]any)["fullName"] != "Олена Коваль" {
		t.Fatalf("search = %v", list)
	}
}

func TestListPaginationAndBadQuery(t *testing.T) {
	s := newServer(t, app.NoVisits{})
	for _, n := range []string{"А", "Б", "В"} {
		s.create(`{"fullName":"` + n + `"}`)
	}
	first := s.do("GET", "/api/people?limit=2", "").json(t)
	cursor, ok := first["nextCursor"].(string)
	if !ok || len(first["items"].([]any)) != 2 {
		t.Fatalf("first page = %v", first)
	}
	second := s.do("GET", "/api/people?limit=2&cursor="+cursor, "").json(t)
	if items := second["items"].([]any); len(items) != 1 || items[0].(map[string]any)["fullName"] != "В" || second["nextCursor"] != nil {
		t.Fatalf("second page = %v", second)
	}

	for _, q := range []string{"cursor=***", "cursor=bm9wZQ", "limit=abc", "archived=maybe"} {
		res := s.do("GET", "/api/people?"+q, "")
		if res.status != http.StatusUnprocessableEntity {
			t.Errorf("%s = %d %s", q, res.status, res.body)
		}
	}
}

func TestOtherOrganizationsPersonIsNotFound(t *testing.T) {
	s := newServer(t, app.NoVisits{})
	p := s.create(`{"fullName":"Олена"}`)
	kyiv, _ := time.LoadLocation("Europe/Kyiv")
	b := s.as(organization.Organization{ID: "org-b", Currency: "UAH", Location: kyiv})
	for _, req := range [][2]string{{"GET", ""}, {"PATCH", ""}, {"POST", "/archive"}} {
		body := ""
		if req[0] == "PATCH" {
			body = `{"fullName":"x"}`
		}
		res := b.do(req[0], "/api/people/"+p["id"].(string)+req[1], body)
		if res.status != http.StatusNotFound || res.code(t) != "not_found" {
			t.Errorf("%s %s = %d %s", req[0], req[1], res.status, res.body)
		}
	}
	if items := b.do("GET", "/api/people", "").json(t)["items"].([]any); len(items) != 0 {
		t.Fatalf("B sees %v", items)
	}
}

// add-calendar: list items carry the last visit date in the organization's zone.
func TestList_LastVisitDate(t *testing.T) {
	at := time.Date(2026, 5, 11, 22, 30, 0, 0, time.UTC) // 12 May 01:30 in Kyiv
	var src fixedVisits = func(id domain.ID) app.VisitActivity { return app.VisitActivity{LastVisit: &at} }
	s := newServer(t, src)
	s.create(`{"fullName":"Олена"}`)
	items := s.do("GET", "/api/people", "").json(t)["items"].([]any)
	if got := items[0].(map[string]any)["lastVisitDate"]; got != "2026-05-12" {
		t.Fatalf("lastVisitDate = %v", got)
	}
	empty := newServer(t, app.NoVisits{})
	empty.create(`{"fullName":"Ірина"}`)
	items = empty.do("GET", "/api/people", "").json(t)["items"].([]any)
	if got, ok := items[0].(map[string]any)["lastVisitDate"]; !ok || got != nil {
		t.Fatalf("no visits: lastVisitDate = %v (present %v)", got, ok)
	}
}
