package bootstrap

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/organization"
)

// finance reads visits, sales and expenses through the other modules.
func TestFinanceAcrossModules(t *testing.T) {
	d := newDataAPI(t)
	a := d.a
	now := time.Now().In(a.Location)
	// Yesterday and today, so that a run just after midnight still has a past visit.
	span := fmt.Sprintf("from=%s&to=%s", now.AddDate(0, 0, -1).Format(time.DateOnly), now.Format(time.DateOnly))
	hourAgo := now.Add(-time.Hour).Format(time.RFC3339)

	person := d.must(a, "POST", "/api/people", `{"fullName":"Олена Коваль"}`, http.StatusCreated)["id"].(string)
	service := d.must(a, "POST", "/api/services", `{"name":"Манікюр","price":50000,"durationMinutes":60}`, http.StatusCreated)["id"].(string)
	// The stock received here has a cost, but is not an expense.
	cream := d.must(a, "POST", "/api/storage/items", `{"name":"Крем","quantity":10,"buyPrice":12000,"sellPrice":20000}`, http.StatusCreated)["id"].(string)
	visit := d.must(a, "POST", "/api/calendar/records", fmt.Sprintf(`{"personId":%q,"serviceId":%q,"startsAt":%q}`, person, service, hourAgo), http.StatusCreated)["id"].(string)
	d.must(a, "POST", "/api/calendar/records", fmt.Sprintf(`{"personId":%q,"serviceId":%q,"startsAt":%q}`, person, service, now.Add(time.Hour).Format(time.RFC3339)), http.StatusCreated)
	sale := d.must(a, "POST", "/api/sales", fmt.Sprintf(`{"personId":%q,"lines":[{"itemId":%q,"quantity":1}],"discount":{"kind":"none"}}`, person, cream), http.StatusCreated)["id"].(string)
	expense := d.must(a, "POST", "/api/expenses", fmt.Sprintf(`{"spentOn":%q,"amount":100000,"purpose":"Оренда"}`, now.Format(time.DateOnly)), http.StatusCreated)["id"].(string)

	check := func(step string, org organization.Organization, income, expenses float64, operations ...string) {
		t.Helper()
		totals := d.must(org, "GET", "/api/finance/summary?"+span, "", http.StatusOK)["totals"].(map[string]any)
		if amountOf(totals["income"]) != income || amountOf(totals["expense"]) != expenses {
			t.Fatalf("%s: totals = %v", step, totals)
		}
		list := d.must(org, "GET", "/api/finance/income?"+span, "", http.StatusOK)
		items := list["items"].([]any)
		if len(items) != len(operations) || list["total"] != float64(len(operations)) {
			t.Fatalf("%s: income = %v", step, list)
		}
		for i, id := range operations {
			if items[i].(map[string]any)["id"] != id {
				t.Fatalf("%s: operation %d = %v, want %s", step, i, items[i], id)
			}
		}
	}
	check("all", a, 70000, 100000, sale, visit)
	first := d.must(a, "GET", "/api/finance/income?"+span, "", http.StatusOK)["items"].([]any)
	if v := first[1].(map[string]any); v["kind"] != "visit" || v["personName"] != "Олена Коваль" || v["serviceName"] != "Манікюр" || amountOf(v["amount"]) != 50000 {
		t.Fatalf("visit = %v", v)
	}
	if s := first[0].(map[string]any); s["kind"] != "sale" || s["personName"] != "Олена Коваль" || s["serviceName"] != nil {
		t.Fatalf("sale = %v", s)
	}
	check("other organization", d.b, 0, 0)

	d.must(a, "POST", "/api/storage/items/"+cream+"/receipts", `{"quantity":3,"totalCost":40000}`, http.StatusCreated)
	check("after a receipt", a, 70000, 100000, sale, visit)
	d.must(a, "POST", "/api/sales/"+sale+"/cancel", "", http.StatusOK)
	check("sale cancelled", a, 50000, 100000, visit)
	if r := d.call(a, "DELETE", "/api/expenses/"+expense, ""); r.status != http.StatusNoContent {
		t.Fatalf("delete expense = %d %s", r.status, r.raw)
	}
	check("expense deleted", a, 50000, 0, visit)
}
