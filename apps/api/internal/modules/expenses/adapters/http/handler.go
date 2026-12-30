// Package http exposes the expenses endpoints (expenses spec):
//
//	GET    /api/expenses?from=&to=&minAmount=&maxAmount=&q=&page=&pageSize=
//	POST   /api/expenses       add an expense
//	GET    /api/expenses/{id}  one expense
//	PATCH  /api/expenses/{id}  change the given fields
//	DELETE /api/expenses/{id}  delete for good
//
// The list bounds are inclusive and optional; total and totalAmount cover
// every matching expense, not only the page. The organization always comes
// from the request context (organization-data-access spec), never from the
// request.
package http

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/expenses/app"
	"github.com/bostud/zapys/apps/api/internal/modules/expenses/domain"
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
	mux.HandleFunc("GET /api/expenses", h.list)
	mux.HandleFunc("POST /api/expenses", h.create)
	mux.HandleFunc("GET /api/expenses/{id}", h.get)
	mux.HandleFunc("PATCH /api/expenses/{id}", h.update)
	mux.HandleFunc("DELETE /api/expenses/{id}", h.delete)
}

// --- JSON shapes ---------------------------------------------------------

type expenseJSON struct {
	ID      string       `json:"id"`
	SpentOn string       `json:"spentOn"`
	Amount  money.Amount `json:"amount"`
	Purpose string       `json:"purpose"`
}

type listJSON struct {
	Items       []expenseJSON `json:"items"`
	Total       int           `json:"total"`
	TotalAmount money.Amount  `json:"totalAmount"`
	Page        int           `json:"page"`
	PageSize    int           `json:"pageSize"`
}

func toExpense(e domain.Expense, org organization.Organization) expenseJSON {
	return expenseJSON{
		ID: string(e.ID), SpentOn: e.SpentOn.Format(time.DateOnly),
		Amount: money.Of(e.Amount, org.Currency), Purpose: e.Purpose,
	}
}

// --- input ---------------------------------------------------------------

type input struct {
	SpentOn httpjson.Date `json:"spentOn"`
	Amount  money.Input   `json:"amount"`
	Purpose *string       `json:"purpose"`
}

// check returns field errors for values that cannot reach the domain; on
// create the amount is required.
func (in input) check(create bool) []httpjson.FieldError {
	var fields []httpjson.FieldError
	if fe := in.SpentOn.Check("spentOn", create); fe != nil {
		fields = append(fields, *fe)
	}
	if fe := in.Amount.Check("amount", create); fe != nil {
		fields = append(fields, *fe)
	}
	return fields
}

func parseList(v url.Values) (app.Query, listquery.Page, []httpjson.FieldError) {
	page, fields := listquery.ParsePage(v)
	date := func(name string) *time.Time {
		d, fe := listquery.ParseDate(v, name)
		if fe != nil {
			fields = append(fields, *fe)
		}
		return d
	}
	amount := func(name string) *int64 {
		s := v.Get(name)
		if s == "" {
			return nil
		}
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil || n < 0 {
			fields = append(fields, httpjson.FieldError{Field: name, Code: "invalid"})
		}
		return &n
	}
	q := app.Query{
		Filter: domain.Filter{
			From: date("from"), To: date("to"),
			Min: amount("minAmount"), Max: amount("maxAmount"), Search: v.Get("q"),
		},
		Limit: page.Size, Offset: page.Offset(),
	}
	return q, page, fields
}

// --- handlers ------------------------------------------------------------

func (h handler) list(w http.ResponseWriter, r *http.Request) {
	org, ok := orgOf(w, r)
	if !ok {
		return
	}
	q, page, fields := parseList(r.URL.Query())
	if len(fields) > 0 {
		httpjson.WriteValidation(w, fields)
		return
	}
	res, err := h.svc.List(r.Context(), domain.OrgID(org.ID), q)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := listJSON{
		Items: make([]expenseJSON, len(res.Items)), Total: res.Total,
		TotalAmount: money.Of(res.TotalAmount, org.Currency), Page: page.Number, PageSize: page.Size,
	}
	for i, e := range res.Items {
		out.Items[i] = toExpense(e, org)
	}
	httpjson.WriteJSON(w, http.StatusOK, out)
}

func (h handler) create(w http.ResponseWriter, r *http.Request) {
	org, ok := orgOf(w, r)
	if !ok {
		return
	}
	var in input
	if !httpjson.Decode(w, r, &in) {
		return
	}
	if fields := in.check(true); len(fields) > 0 {
		httpjson.WriteValidation(w, fields)
		return
	}
	d := domain.Draft{SpentOn: in.SpentOn.Value, Amount: in.Amount.Value()}
	if in.Purpose != nil {
		d.Purpose = *in.Purpose
	}
	e, err := h.svc.Create(r.Context(), domain.OrgID(org.ID), d, org.Location)
	h.reply(w, r, http.StatusCreated, e, org, err)
}

func (h handler) get(w http.ResponseWriter, r *http.Request) {
	org, ok := orgOf(w, r)
	if !ok {
		return
	}
	e, err := h.svc.Get(r.Context(), domain.OrgID(org.ID), domain.ID(r.PathValue("id")))
	h.reply(w, r, http.StatusOK, e, org, err)
}

func (h handler) update(w http.ResponseWriter, r *http.Request) {
	org, ok := orgOf(w, r)
	if !ok {
		return
	}
	var in input
	if !httpjson.Decode(w, r, &in) {
		return
	}
	if fields := in.check(false); len(fields) > 0 {
		httpjson.WriteValidation(w, fields)
		return
	}
	p := app.Patch{Purpose: in.Purpose}
	if in.SpentOn.Set {
		p.SpentOn = &in.SpentOn.Value
	}
	if in.Amount.Set() {
		v := in.Amount.Value()
		p.Amount = &v
	}
	e, err := h.svc.Update(r.Context(), domain.OrgID(org.ID), domain.ID(r.PathValue("id")), p, org.Location)
	h.reply(w, r, http.StatusOK, e, org, err)
}

func (h handler) delete(w http.ResponseWriter, r *http.Request) {
	org, ok := orgOf(w, r)
	if !ok {
		return
	}
	if err := h.svc.Delete(r.Context(), domain.OrgID(org.ID), domain.ID(r.PathValue("id"))); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h handler) reply(w http.ResponseWriter, r *http.Request, status int, e domain.Expense, org organization.Organization, err error) {
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpjson.WriteJSON(w, status, toExpense(e, org))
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
	switch {
	case errors.As(err, &ve):
		fields := make([]httpjson.FieldError, len(ve.Fields))
		for i, f := range ve.Fields {
			fields[i] = httpjson.FieldError{Field: f.Field, Code: f.Code}
		}
		httpjson.WriteValidation(w, fields)
	case errors.Is(err, domain.ErrNotFound):
		httpjson.WriteError(w, http.StatusNotFound, "not_found", "Витрату не знайдено")
	default:
		h.log.ErrorContext(r.Context(), "expenses request failed", "error", err.Error())
		httpjson.WriteInternal(w)
	}
}
