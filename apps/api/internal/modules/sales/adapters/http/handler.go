// Package http exposes the sales endpoints (sales spec):
//
//	GET  /api/sales?period=&date=&personId=  sales of the period, newest first, with totals
//	POST /api/sales                          make a sale (takes the items out of stock)
//	GET  /api/sales/{id}                     one sale
//	POST /api/sales/{id}/cancel              cancel a sale (puts the items back)
//
// period is day, week, month (the default), quarter or year; date defaults
// to today in the organization's zone. The organization always comes from
// the request context (organization-data-access spec), never from the request.
package http

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/organization"
	"github.com/bostud/zapys/apps/api/internal/modules/sales/app"
	"github.com/bostud/zapys/apps/api/internal/modules/sales/domain"
	"github.com/bostud/zapys/apps/api/internal/platform/httpjson"
	"github.com/bostud/zapys/apps/api/internal/platform/money"
	"github.com/bostud/zapys/apps/api/internal/platform/period"
)

type handler struct {
	svc *app.Service
	log *slog.Logger
	now func() time.Time
}

// Register mounts the endpoints; mount them behind RequireOrganization.
func Register(mux *http.ServeMux, svc *app.Service, log *slog.Logger, now func() time.Time) {
	h := handler{svc: svc, log: log, now: now}
	mux.HandleFunc("GET /api/sales", h.list)
	mux.HandleFunc("POST /api/sales", h.create)
	mux.HandleFunc("GET /api/sales/{id}", h.get)
	mux.HandleFunc("POST /api/sales/{id}/cancel", h.cancel)
}

// --- JSON shapes ---------------------------------------------------------

type personJSON struct {
	ID       string `json:"id"`
	FullName string `json:"fullName"`
}

type discountJSON struct {
	Kind    string `json:"kind"`
	Percent *int   `json:"percent"`
}

type lineJSON struct {
	ItemID    string       `json:"itemId"`
	ItemName  string       `json:"itemName"`
	Quantity  int64        `json:"quantity"`
	UnitPrice money.Amount `json:"unitPrice"`
	UnitCost  money.Amount `json:"unitCost"`
	Subtotal  money.Amount `json:"subtotal"`
	Final     money.Amount `json:"final"`
	Cost      money.Amount `json:"cost"`
	Profit    money.Amount `json:"profit"`
}

type saleJSON struct {
	ID             string       `json:"id"`
	Person         personJSON   `json:"person"`
	SoldAt         string       `json:"soldAt"`
	Status         string       `json:"status"`
	CancelledAt    *string      `json:"cancelledAt"`
	Discount       discountJSON `json:"discount"`
	Subtotal       money.Amount `json:"subtotal"`
	DiscountAmount money.Amount `json:"discountAmount"`
	Final          money.Amount `json:"final"`
	Cost           money.Amount `json:"cost"`
	Profit         money.Amount `json:"profit"`
	Lines          []lineJSON   `json:"lines"`
}

type totalsJSON struct {
	Count    int          `json:"count"`
	Revenue  money.Amount `json:"revenue"`
	Discount money.Amount `json:"discount"`
	Cost     money.Amount `json:"cost"`
	Profit   money.Amount `json:"profit"`
}

type listJSON struct {
	Items  []saleJSON   `json:"items"`
	Totals totalsJSON   `json:"totals"`
	Period period.Range `json:"period"`
}

func toSale(c app.Card, org organization.Organization) saleJSON {
	m := func(minor int64) money.Amount { return money.Of(minor, org.Currency) }
	out := saleJSON{
		ID: string(c.ID), Person: personJSON{ID: c.PersonID, FullName: c.PersonName},
		SoldAt: c.SoldAt.In(org.Location).Format(time.RFC3339), Status: string(c.Status),
		Discount: discountJSON{Kind: string(c.Discount.Kind)},
		Subtotal: m(c.Subtotal), DiscountAmount: m(c.DiscountAmount), Final: m(c.Final),
		Cost: m(c.Cost), Profit: m(c.Profit()), Lines: make([]lineJSON, len(c.Lines)),
	}
	if c.Discount.Kind == domain.Percent {
		p := c.Discount.Percent
		out.Discount.Percent = &p
	}
	if c.CancelledAt != nil {
		at := c.CancelledAt.In(org.Location).Format(time.RFC3339)
		out.CancelledAt = &at
	}
	for i, l := range c.Lines {
		out.Lines[i] = lineJSON{
			ItemID: l.ItemID, ItemName: l.ItemName, Quantity: l.Quantity,
			UnitPrice: m(l.UnitPrice), UnitCost: m(l.UnitCost), Subtotal: m(l.Subtotal()),
			Final: m(l.Final), Cost: m(l.Cost()), Profit: m(l.Profit()),
		}
	}
	return out
}

// --- input ---------------------------------------------------------------

type lineInput struct {
	ItemID    string       `json:"itemId"`
	Quantity  httpjson.Int `json:"quantity"`
	UnitPrice money.Input  `json:"unitPrice"`
}

type discountInput struct {
	Kind       string       `json:"kind"`
	Percent    httpjson.Int `json:"percent"`
	Amount     money.Input  `json:"amount"`
	FinalPrice money.Input  `json:"finalPrice"`
}

type saleInput struct {
	PersonID string        `json:"personId"`
	SoldAt   httpjson.Time `json:"soldAt"`
	Lines    []lineInput   `json:"lines"`
	Discount discountInput `json:"discount"`
}

// draft turns the input into a domain draft, or field errors for values
// that cannot reach the domain.
func (in saleInput) draft() (domain.Draft, []httpjson.FieldError) {
	var fields []httpjson.FieldError
	add := func(fe *httpjson.FieldError) {
		if fe != nil {
			fields = append(fields, *fe)
		}
	}
	d := domain.Draft{PersonID: in.PersonID, Lines: make([]domain.LineDraft, len(in.Lines))}
	add(in.SoldAt.Check("soldAt", false))
	if in.SoldAt.Set {
		at := in.SoldAt.Value
		d.SoldAt = &at
	}
	for i, l := range in.Lines {
		prefix := fmt.Sprintf("lines[%d].", i)
		add(l.Quantity.Check(prefix+"quantity", true))
		add(l.UnitPrice.Valid(prefix + "unitPrice"))
		d.Lines[i] = domain.LineDraft{ItemID: l.ItemID, Quantity: int64(l.Quantity.Value)}
		if l.UnitPrice.Set() {
			p := l.UnitPrice.Value()
			d.Lines[i].UnitPrice = &p
		}
	}
	dis := in.Discount
	d.Discount = domain.Discount{Kind: domain.DiscountKind(dis.Kind)}
	var value *httpjson.FieldError
	switch d.Discount.Kind {
	case domain.Percent:
		value = dis.Percent.Check("discount", true)
		d.Discount.Percent = dis.Percent.Value
	case domain.Amount:
		value = dis.Amount.Check("discount", true)
		d.Discount.Amount = dis.Amount.Value()
	case domain.FinalPrice:
		value = dis.FinalPrice.Check("discount", true)
		d.Discount.FinalPrice = dis.FinalPrice.Value()
	}
	add(value)
	return d, fields
}

// --- handlers ------------------------------------------------------------

func (h handler) create(w http.ResponseWriter, r *http.Request) {
	org, ok := orgOf(w, r)
	if !ok {
		return
	}
	var in saleInput
	if !httpjson.Decode(w, r, &in) {
		return
	}
	d, fields := in.draft()
	if len(fields) > 0 {
		httpjson.WriteValidation(w, fields)
		return
	}
	c, err := h.svc.Create(r.Context(), domain.OrgID(org.ID), d)
	h.reply(w, r, http.StatusCreated, c, org, err)
}

func (h handler) get(w http.ResponseWriter, r *http.Request) {
	org, ok := orgOf(w, r)
	if !ok {
		return
	}
	c, err := h.svc.Get(r.Context(), domain.OrgID(org.ID), domain.ID(r.PathValue("id")))
	h.reply(w, r, http.StatusOK, c, org, err)
}

func (h handler) cancel(w http.ResponseWriter, r *http.Request) {
	org, ok := orgOf(w, r)
	if !ok {
		return
	}
	c, err := h.svc.Cancel(r.Context(), domain.OrgID(org.ID), domain.ID(r.PathValue("id")))
	h.reply(w, r, http.StatusOK, c, org, err)
}

func (h handler) list(w http.ResponseWriter, r *http.Request) {
	org, ok := orgOf(w, r)
	if !ok {
		return
	}
	v := r.URL.Query()
	kind := v.Get("period")
	if kind == "" {
		kind = string(period.Month)
	}
	rng, err := period.Parse(kind, v.Get("date"), h.now(), org.Location)
	if fields := period.InvalidFields(err); len(fields) > 0 {
		httpjson.WriteValidation(w, fields)
		return
	}
	res, err := h.svc.List(r.Context(), domain.OrgID(org.ID), app.Query{
		Range: app.Range{From: rng.From, To: rng.To}, PersonID: v.Get("personId"),
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	m := func(minor int64) money.Amount { return money.Of(minor, org.Currency) }
	t := res.Totals
	out := listJSON{
		Items:  make([]saleJSON, len(res.Sales)),
		Totals: totalsJSON{Count: t.Count, Revenue: m(t.Revenue), Discount: m(t.Discount), Cost: m(t.Cost), Profit: m(t.Profit)},
		Period: rng,
	}
	for i, c := range res.Sales {
		out.Items[i] = toSale(c, org)
	}
	httpjson.WriteJSON(w, http.StatusOK, out)
}

func (h handler) reply(w http.ResponseWriter, r *http.Request, status int, c app.Card, org organization.Organization, err error) {
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpjson.WriteJSON(w, status, toSale(c, org))
}

func orgOf(w http.ResponseWriter, r *http.Request) (organization.Organization, bool) {
	org, ok := organization.From(r.Context())
	if !ok {
		httpjson.WriteError(w, http.StatusConflict, "organization_required", "Спершу створіть організацію")
	}
	return org, ok
}

type shortItemJSON struct {
	ItemID    string `json:"itemId"`
	Name      string `json:"name"`
	Available int64  `json:"available"`
}

type shortJSON struct {
	Error struct {
		Code    string          `json:"code"`
		Message string          `json:"message"`
		Items   []shortItemJSON `json:"items"`
	} `json:"error"`
}

func (h handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var (
		ve    *domain.ValidationError
		short *domain.InsufficientStockError
	)
	switch {
	case errors.As(err, &ve):
		fields := make([]httpjson.FieldError, len(ve.Fields))
		for i, f := range ve.Fields {
			fields[i] = httpjson.FieldError{Field: f.Field, Code: f.Code}
		}
		httpjson.WriteValidation(w, fields)
	case errors.As(err, &short):
		var body shortJSON
		body.Error.Code, body.Error.Message = "insufficient_stock", "На складі недостатньо товару"
		body.Error.Items = make([]shortItemJSON, len(short.Items))
		for i, it := range short.Items {
			body.Error.Items[i] = shortItemJSON{ItemID: it.ItemID, Name: it.Name, Available: it.Available}
		}
		httpjson.WriteJSON(w, http.StatusConflict, body)
	case errors.Is(err, domain.ErrAlreadyCancelled):
		httpjson.WriteError(w, http.StatusConflict, "sale_cancelled", "Продаж уже скасовано")
	case errors.Is(err, domain.ErrNotFound):
		httpjson.WriteError(w, http.StatusNotFound, "not_found", "Продаж не знайдено")
	default:
		h.log.ErrorContext(r.Context(), "sales request failed", "error", err.Error())
		httpjson.WriteInternal(w)
	}
}
