package http_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	financehttp "github.com/bostud/zapys/apps/api/internal/modules/finance/adapters/http"
	"github.com/bostud/zapys/apps/api/internal/modules/finance/app"
	"github.com/bostud/zapys/apps/api/internal/modules/finance/domain"
	"github.com/bostud/zapys/apps/api/internal/modules/organization"
)

var may14 = time.Date(2026, 5, 14, 0, 0, 0, 0, time.UTC)

type income struct{}

func (income) ByDay(context.Context, string, app.Span, *time.Location) ([]domain.DayAmount, error) {
	return []domain.DayAmount{{Day: may14, Amount: 99500}}, nil
}

func (income) Latest(_ context.Context, _ string, _ app.Span, limit int) ([]domain.Operation, int, error) {
	all := []domain.Operation{
		{Kind: domain.Sale, ID: "s1", At: may14.Add(9 * time.Hour), Amount: 49500, Person: "Олена"},
		{Kind: domain.Visit, ID: "v1", At: may14.Add(7 * time.Hour), Amount: 50000, Person: "Ірина", Service: "Манікюр"},
	}
	return all[:min(limit, 2)], 2, nil
}

type expenses struct{}

func (expenses) ByDay(context.Context, string, time.Time, time.Time) ([]domain.DayAmount, error) {
	return []domain.DayAmount{{Day: may14, Amount: 1000}}, nil
}

func get(t *testing.T, target string, withOrg bool) (int, map[string]any) {
	t.Helper()
	mux := http.NewServeMux()
	financehttp.Register(mux, app.NewService([]app.IncomeSource{income{}}, expenses{}), slog.New(slog.DiscardHandler))
	req := httptest.NewRequest("GET", target, nil)
	if withOrg {
		kyiv, _ := time.LoadLocation("Europe/Kyiv")
		req = req.WithContext(organization.WithOrg(context.Background(), organization.Organization{ID: "a", Currency: "UAH", Location: kyiv}))
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	var v map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("%s: %q %v", target, rec.Body.String(), err)
	}
	return rec.Code, v
}

func parse(t *testing.T, s string) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestSummary(t *testing.T) {
	code, got := get(t, "/api/finance/summary?from=2026-05-13&to=2026-05-14", true)
	want := parse(t, `{"from":"2026-05-13","to":"2026-05-14","unit":"day",
		"buckets":[
			{"from":"2026-05-13","to":"2026-05-13","income":{"amount":0,"currency":"UAH"},"expense":{"amount":0,"currency":"UAH"}},
			{"from":"2026-05-14","to":"2026-05-14","income":{"amount":99500,"currency":"UAH"},"expense":{"amount":1000,"currency":"UAH"}}],
		"totals":{"income":{"amount":99500,"currency":"UAH"},"expense":{"amount":1000,"currency":"UAH"}}}`)
	if code != http.StatusOK || !reflect.DeepEqual(got, want) {
		t.Fatalf("summary = %d %v", code, got)
	}
}

func TestIncome(t *testing.T) {
	code, got := get(t, "/api/finance/income?from=2026-05-14&to=2026-05-14", true)
	want := parse(t, `{"items":[
			{"kind":"sale","id":"s1","at":"2026-05-14T12:00:00+03:00","amount":{"amount":49500,"currency":"UAH"},"personName":"Олена","serviceName":null},
			{"kind":"visit","id":"v1","at":"2026-05-14T10:00:00+03:00","amount":{"amount":50000,"currency":"UAH"},"personName":"Ірина","serviceName":"Манікюр"}],
		"total":2,"page":1,"pageSize":20}`)
	if code != http.StatusOK || !reflect.DeepEqual(got, want) {
		t.Fatalf("income = %d %v", code, got)
	}
	_, got = get(t, "/api/finance/income?from=2026-05-14&to=2026-05-14&page=2&pageSize=1", true)
	if items := got["items"].([]any); len(items) != 1 || items[0].(map[string]any)["id"] != "v1" || got["page"] != float64(2) {
		t.Fatalf("second page = %v", got)
	}
}

func TestValidation(t *testing.T) {
	for _, path := range []string{"/api/finance/summary", "/api/finance/income"} {
		for query, want := range map[string]string{
			"":                              `"field":"from"`,
			"from=2026-05-01":               `"field":"to"`,
			"from=x&to=2026-05-01":          `"field":"from"`,
			"from=2026-05-14&to=2026-05-01": `"field":"from"`,
			"from=2016-05-01&to=2026-05-01": `"field":"to"`,
		} {
			code, got := get(t, path+"?"+query, true)
			raw, _ := json.Marshal(got)
			if code != http.StatusUnprocessableEntity || !strings.Contains(string(raw), want) {
				t.Errorf("%s?%s = %d %s", path, query, code, raw)
			}
		}
		if code, _ := get(t, path+"?from=2026-05-01&to=2026-05-01", false); code != http.StatusConflict {
			t.Errorf("%s without an organization = %d", path, code)
		}
	}
	if code, _ := get(t, "/api/finance/income?from=2026-05-01&to=2026-05-01&page=0", true); code != http.StatusUnprocessableEntity {
		t.Errorf("page 0 = %d", code)
	}
}
