// Package http exposes the finance endpoints (finance spec):
//
//	GET /api/finance/summary?from=&to=                 chart buckets and totals
//	GET /api/finance/income?from=&to=&page=&pageSize=  income operations, latest first
//
// from and to are dates (YYYY-MM-DD) in the organization's zone, both
// required and included. Expense operations are GET /api/expenses. The
// organization always comes from the request context
// (organization-data-access spec), never from the request.
package http

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/finance/app"
	"github.com/bostud/zapys/apps/api/internal/modules/finance/domain"
	"github.com/bostud/zapys/apps/api/internal/modules/organization"
	"github.com/bostud/zapys/apps/api/internal/platform/httpjson"
	"github.com/bostud/zapys/apps/api/internal/platform/listquery"
	"github.com/bostud/zapys/apps/api/internal/platform/money"
)

type handler struct {
	svc *app.Service
	log *slog.Logger
}

// Register mounts the endpoints; mount them behind RequireOrganization.
func Register(mux *http.ServeMux, svc *app.Service, log *slog.Logger) {
	h := handler{svc: svc, log: log}
	mux.HandleFunc("GET /api/finance/summary", h.summary)
	mux.HandleFunc("GET /api/finance/income", h.income)
}

type amountsJSON struct {
	Income  money.Amount `json:"income"`
	Expense money.Amount `json:"expense"`
}

type bucketJSON struct {
	From string `json:"from"`
	To   string `json:"to"`
	amountsJSON
}

type summaryJSON struct {
	From    string       `json:"from"`
	To      string       `json:"to"`
	Unit    domain.Unit  `json:"unit"`
	Buckets []bucketJSON `json:"buckets"`
	Totals  amountsJSON  `json:"totals"`
}

type operationJSON struct {
	Kind        domain.Kind  `json:"kind"`
	ID          string       `json:"id"`
	At          string       `json:"at"`
	Amount      money.Amount `json:"amount"`
	PersonName  string       `json:"personName"`
	ServiceName *string      `json:"serviceName"`
}

type incomeJSON struct {
	Items    []operationJSON `json:"items"`
	Total    int             `json:"total"`
	Page     int             `json:"page"`
	PageSize int             `json:"pageSize"`
}

func (h handler) summary(w http.ResponseWriter, r *http.Request) {
	org, ok := orgOf(w, r)
	if !ok {
		return
	}
	rng, fields := parseRange(r.URL.Query())
	if len(fields) > 0 {
		httpjson.WriteValidation(w, fields)
		return
	}
	s, err := h.svc.Summary(r.Context(), org.ID, rng, org.Location)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	amounts := func(income, expense int64) amountsJSON {
		return amountsJSON{Income: money.Of(income, org.Currency), Expense: money.Of(expense, org.Currency)}
	}
	out := summaryJSON{
		From: s.From.Format(time.DateOnly), To: s.To.Format(time.DateOnly), Unit: s.Unit,
		Buckets: make([]bucketJSON, len(s.Buckets)), Totals: amounts(s.Income, s.Expense),
	}
	for i, b := range s.Buckets {
		out.Buckets[i] = bucketJSON{
			From: b.From.Format(time.DateOnly), To: b.To.Format(time.DateOnly), amountsJSON: amounts(b.Income, b.Expense),
		}
	}
	httpjson.WriteJSON(w, http.StatusOK, out)
}

func (h handler) income(w http.ResponseWriter, r *http.Request) {
	org, ok := orgOf(w, r)
	if !ok {
		return
	}
	v := r.URL.Query()
	rng, fields := parseRange(v)
	page, pageFields := listquery.ParsePage(v)
	if fields = append(fields, pageFields...); len(fields) > 0 {
		httpjson.WriteValidation(w, fields)
		return
	}
	res, err := h.svc.Income(r.Context(), org.ID, rng, org.Location, page.Size, page.Offset())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := incomeJSON{Items: make([]operationJSON, len(res.Items)), Total: res.Total, Page: page.Number, PageSize: page.Size}
	for i, o := range res.Items {
		out.Items[i] = operationJSON{
			Kind: o.Kind, ID: o.ID, At: o.At.In(org.Location).Format(time.RFC3339),
			Amount: money.Of(o.Amount, org.Currency), PersonName: o.Person,
		}
		if o.Service != "" {
			out.Items[i].ServiceName = &o.Service
		}
	}
	httpjson.WriteJSON(w, http.StatusOK, out)
}

// parseRange reads the required dates from and to.
func parseRange(v url.Values) (domain.Range, []httpjson.FieldError) {
	var fields []httpjson.FieldError
	date := func(name string) time.Time {
		d, fe := listquery.ParseDate(v, name)
		if d == nil {
			if fe == nil {
				fe = &httpjson.FieldError{Field: name, Code: "required"}
			}
			fields = append(fields, *fe)
			return time.Time{}
		}
		return *d
	}
	// Read both dates first: date appends to fields, and Go does not order
	// that against reading fields in one return statement.
	rng := domain.Range{From: date("from"), To: date("to")}
	return rng, fields
}

func orgOf(w http.ResponseWriter, r *http.Request) (organization.Organization, bool) {
	org, ok := organization.From(r.Context())
	if !ok {
		httpjson.WriteError(w, http.StatusConflict, "organization_required", "Спершу створіть організацію")
	}
	return org, ok
}

func (h handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var ve *domain.ValidationError
	if errors.As(err, &ve) {
		httpjson.WriteValidation(w, []httpjson.FieldError{{Field: ve.Field, Code: ve.Code}})
		return
	}
	h.log.ErrorContext(r.Context(), "finance request failed", "error", err.Error())
	httpjson.WriteInternal(w)
}
