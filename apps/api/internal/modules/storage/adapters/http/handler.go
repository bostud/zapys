// Package http exposes the storage endpoints (storage spec):
//
//	GET   /api/storage/items?q=&filter=&period=&date=  list, totals, sales in the period
//	POST  /api/storage/items                           add an item (with its initial quantity)
//	GET   /api/storage/items/{id}                      one item
//	PATCH /api/storage/items/{id}                      edit name, unit, prices
//	POST  /api/storage/items/{id}/receipts             receive stock
//	POST  /api/storage/items/{id}/write-offs           write stock off
//	POST  /api/storage/items/{id}/archive|restore      archive, restore
//	GET   /api/storage/items/{id}/movements            history, newest first
//
// filter is all (active, the default), in_stock, out_of_stock or archived.
// period is week, month (the default), quarter or year; date defaults to
// today in the organization's zone. The organization always comes from the
// request context (organization-data-access spec), never from the request.
package http

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/organization"
	"github.com/bostud/zapys/apps/api/internal/modules/storage/app"
	"github.com/bostud/zapys/apps/api/internal/modules/storage/domain"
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
	mux.HandleFunc("GET /api/storage/items", h.list)
	mux.HandleFunc("POST /api/storage/items", h.create)
	mux.HandleFunc("GET /api/storage/items/{id}", h.get)
	mux.HandleFunc("PATCH /api/storage/items/{id}", h.update)
	mux.HandleFunc("POST /api/storage/items/{id}/receipts", h.receive)
	mux.HandleFunc("POST /api/storage/items/{id}/write-offs", h.writeOff)
	mux.HandleFunc("POST /api/storage/items/{id}/archive", h.setArchived(true))
	mux.HandleFunc("POST /api/storage/items/{id}/restore", h.setArchived(false))
	mux.HandleFunc("GET /api/storage/items/{id}/movements", h.movements)
}

// --- JSON shapes ---------------------------------------------------------

type itemJSON struct {
	ID            string       `json:"id"`
	Name          string       `json:"name"`
	Unit          string       `json:"unit"`
	Quantity      int64        `json:"quantity"`
	BuyPrice      money.Amount `json:"buyPrice"`
	SellPrice     money.Amount `json:"sellPrice"`
	UnitProfit    money.Amount `json:"unitProfit"`
	StockCost     money.Amount `json:"stockCost"`
	StockValue    money.Amount `json:"stockValue"`
	StockProfit   money.Amount `json:"stockProfit"`
	ReceivedTotal int64        `json:"receivedTotal"`
	Archived      bool         `json:"archived"`
	CreatedAt     time.Time    `json:"createdAt"`
}

type salesJSON struct {
	LastSoldDate *string      `json:"lastSoldDate"`
	Sold         int64        `json:"sold"`
	Profit       money.Amount `json:"profit"`
}

type rowJSON struct {
	itemJSON
	Sales salesJSON `json:"sales"`
}

type totalsJSON struct {
	StockCost   money.Amount `json:"stockCost"`
	StockValue  money.Amount `json:"stockValue"`
	StockProfit money.Amount `json:"stockProfit"`
	SalesProfit money.Amount `json:"salesProfit"`
}

type listJSON struct {
	Items  []rowJSON    `json:"items"`
	Totals totalsJSON   `json:"totals"`
	Period period.Range `json:"period"`
}

type movementJSON struct {
	ID         string        `json:"id"`
	Kind       string        `json:"kind"`
	Quantity   int64         `json:"quantity"`
	UnitCost   *money.Amount `json:"unitCost"`
	TotalCost  *money.Amount `json:"totalCost"`
	Reason     *string       `json:"reason"`
	Comment    *string       `json:"comment"`
	SaleID     *string       `json:"saleId"`
	OccurredAt string        `json:"occurredAt"`
}

func toItem(it domain.Item, currency string) itemJSON {
	v := it.Values()
	m := func(minor int64) money.Amount { return money.Of(minor, currency) }
	return itemJSON{
		ID: string(it.ID), Name: it.Name, Unit: it.Unit, Quantity: it.Quantity,
		BuyPrice: m(it.BuyPrice), SellPrice: m(it.SellPrice), UnitProfit: m(v.UnitProfit),
		StockCost: m(v.StockCost), StockValue: m(v.StockValue), StockProfit: m(v.StockProfit),
		ReceivedTotal: it.ReceivedTotal, Archived: it.Archived(), CreatedAt: it.CreatedAt.UTC(),
	}
}

func toMovement(mv domain.Movement, org organization.Organization) movementJSON {
	opt := func(s string) *string {
		if s == "" {
			return nil
		}
		return &s
	}
	cost := func(minor *int64) *money.Amount {
		if minor == nil {
			return nil
		}
		a := money.Of(*minor, org.Currency)
		return &a
	}
	return movementJSON{
		ID: mv.ID, Kind: string(mv.Kind), Quantity: mv.QuantityDelta,
		UnitCost: cost(mv.UnitCost), TotalCost: cost(mv.TotalCost),
		Reason: opt(mv.Reason), Comment: opt(mv.Comment), SaleID: opt(mv.SaleID),
		OccurredAt: mv.OccurredAt.In(org.Location).Format(time.RFC3339),
	}
}

// --- input ---------------------------------------------------------------

type itemInput struct {
	Name      *string      `json:"name"`
	Unit      *string      `json:"unit"`
	Quantity  httpjson.Int `json:"quantity"`
	BuyPrice  money.Input  `json:"buyPrice"`
	SellPrice money.Input  `json:"sellPrice"`
}

// check returns field errors for values that cannot reach the domain. On
// create both prices are required; on update a present null is.
func (in itemInput) check(create bool) []httpjson.FieldError {
	var fields []httpjson.FieldError
	add := func(fe *httpjson.FieldError) {
		if fe != nil {
			fields = append(fields, *fe)
		}
	}
	add(in.BuyPrice.Check("buyPrice", create))
	add(in.SellPrice.Check("sellPrice", create))
	if in.Quantity.Bad {
		add(&httpjson.FieldError{Field: "quantity", Code: "invalid"})
	}
	return fields
}

type receiptInput struct {
	Quantity  httpjson.Int `json:"quantity"`
	UnitCost  money.Input  `json:"unitCost"`
	TotalCost money.Input  `json:"totalCost"`
}

type writeOffInput struct {
	Quantity httpjson.Int `json:"quantity"`
	Reason   string       `json:"reason"`
	Comment  string       `json:"comment"`
}

// costOf is an optional cost: nil when absent or null.
func costOf(in money.Input) *int64 {
	if !in.Set() {
		return nil
	}
	v := in.Value()
	return &v
}

// --- handlers ------------------------------------------------------------

func (h handler) create(w http.ResponseWriter, r *http.Request) {
	org, ok := orgOf(w, r)
	if !ok {
		return
	}
	var in itemInput
	if !httpjson.Decode(w, r, &in) {
		return
	}
	if fields := in.check(true); len(fields) > 0 {
		httpjson.WriteValidation(w, fields)
		return
	}
	d := domain.Draft{BuyPrice: in.BuyPrice.Value(), SellPrice: in.SellPrice.Value()}
	if in.Name != nil {
		d.Name = *in.Name
	}
	if in.Unit != nil {
		d.Unit = *in.Unit
	}
	it, err := h.svc.CreateItem(r.Context(), domain.OrgID(org.ID), d, int64(in.Quantity.Value))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpjson.WriteJSON(w, http.StatusCreated, toItem(it, org.Currency))
}

func (h handler) get(w http.ResponseWriter, r *http.Request) {
	org, ok := orgOf(w, r)
	if !ok {
		return
	}
	it, err := h.svc.GetItem(r.Context(), domain.OrgID(org.ID), domain.ID(r.PathValue("id")))
	h.reply(w, r, http.StatusOK, it, org, err)
}

func (h handler) update(w http.ResponseWriter, r *http.Request) {
	org, ok := orgOf(w, r)
	if !ok {
		return
	}
	var in itemInput
	if !httpjson.Decode(w, r, &in) {
		return
	}
	if fields := in.check(false); len(fields) > 0 {
		httpjson.WriteValidation(w, fields)
		return
	}
	patch := app.Patch{Name: in.Name, Unit: in.Unit, BuyPrice: costOf(in.BuyPrice), SellPrice: costOf(in.SellPrice)}
	if in.Quantity.Present {
		q := int64(in.Quantity.Value)
		patch.Quantity = &q
	}
	it, err := h.svc.UpdateItem(r.Context(), domain.OrgID(org.ID), domain.ID(r.PathValue("id")), patch)
	h.reply(w, r, http.StatusOK, it, org, err)
}

func (h handler) receive(w http.ResponseWriter, r *http.Request) {
	org, ok := orgOf(w, r)
	if !ok {
		return
	}
	var in receiptInput
	if !httpjson.Decode(w, r, &in) {
		return
	}
	var fields []httpjson.FieldError
	for _, fe := range []*httpjson.FieldError{in.Quantity.Check("quantity", true), in.UnitCost.Valid("unitCost"), in.TotalCost.Valid("totalCost")} {
		if fe != nil {
			fields = append(fields, *fe)
		}
	}
	if len(fields) > 0 {
		httpjson.WriteValidation(w, fields)
		return
	}
	d := domain.ReceiptDraft{Quantity: int64(in.Quantity.Value), UnitCost: costOf(in.UnitCost), TotalCost: costOf(in.TotalCost)}
	it, err := h.svc.Receive(r.Context(), domain.OrgID(org.ID), domain.ID(r.PathValue("id")), d)
	h.reply(w, r, http.StatusCreated, it, org, err)
}

func (h handler) writeOff(w http.ResponseWriter, r *http.Request) {
	org, ok := orgOf(w, r)
	if !ok {
		return
	}
	var in writeOffInput
	if !httpjson.Decode(w, r, &in) {
		return
	}
	if fe := in.Quantity.Check("quantity", true); fe != nil {
		httpjson.WriteValidation(w, []httpjson.FieldError{*fe})
		return
	}
	d := domain.WriteOffDraft{Quantity: int64(in.Quantity.Value), Reason: in.Reason, Comment: in.Comment}
	it, err := h.svc.WriteOff(r.Context(), domain.OrgID(org.ID), domain.ID(r.PathValue("id")), d)
	h.reply(w, r, http.StatusCreated, it, org, err)
}

func (h handler) setArchived(archived bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		org, ok := orgOf(w, r)
		if !ok {
			return
		}
		id := domain.ID(r.PathValue("id"))
		var (
			it  domain.Item
			err error
		)
		if archived {
			it, err = h.svc.Archive(r.Context(), domain.OrgID(org.ID), id)
		} else {
			it, err = h.svc.Restore(r.Context(), domain.OrgID(org.ID), id)
		}
		h.reply(w, r, http.StatusOK, it, org, err)
	}
}

func (h handler) movements(w http.ResponseWriter, r *http.Request) {
	org, ok := orgOf(w, r)
	if !ok {
		return
	}
	list, err := h.svc.Movements(r.Context(), domain.OrgID(org.ID), domain.ID(r.PathValue("id")))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := make([]movementJSON, len(list))
	for i, mv := range list {
		out[i] = toMovement(mv, org)
	}
	httpjson.WriteJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (h handler) list(w http.ResponseWriter, r *http.Request) {
	org, ok := orgOf(w, r)
	if !ok {
		return
	}
	v := r.URL.Query()
	var fields []httpjson.FieldError
	stock, ok := app.ParseStock(v.Get("filter"))
	if !ok {
		fields = append(fields, httpjson.FieldError{Field: "filter", Code: "invalid"})
	}
	kind := v.Get("period")
	if kind == "" {
		kind = string(period.Month)
	}
	rng, err := period.Parse(kind, v.Get("date"), h.now(), org.Location)
	fields = append(fields, period.InvalidFields(err)...)
	if err == nil && rng.Kind == period.Day {
		// Sales statistics of storage are by week, month, quarter or year.
		fields = append(fields, httpjson.FieldError{Field: "period", Code: "invalid"})
	}
	if len(fields) > 0 {
		httpjson.WriteValidation(w, fields)
		return
	}
	res, err := h.svc.List(r.Context(), domain.OrgID(org.ID), app.ListQuery{
		Filter: app.Filter{Search: v.Get("q"), Stock: stock},
		Range:  app.Range{From: rng.From, To: rng.To},
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	m := func(minor int64) money.Amount { return money.Of(minor, org.Currency) }
	out := listJSON{
		Items: make([]rowJSON, len(res.Rows)),
		Totals: totalsJSON{
			StockCost: m(res.Totals.StockCost), StockValue: m(res.Totals.StockValue),
			StockProfit: m(res.Totals.StockProfit), SalesProfit: m(res.SalesProfit),
		},
		Period: rng,
	}
	for i, row := range res.Rows {
		s := salesJSON{Sold: row.Sales.Sold, Profit: m(row.Sales.Profit)}
		if row.Sales.LastSoldAt != nil {
			d := row.Sales.LastSoldAt.In(org.Location).Format(time.DateOnly)
			s.LastSoldDate = &d
		}
		out.Items[i] = rowJSON{itemJSON: toItem(row.Item, org.Currency), Sales: s}
	}
	httpjson.WriteJSON(w, http.StatusOK, out)
}

func (h handler) reply(w http.ResponseWriter, r *http.Request, status int, it domain.Item, org organization.Organization, err error) {
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpjson.WriteJSON(w, status, toItem(it, org.Currency))
}

func orgOf(w http.ResponseWriter, r *http.Request) (organization.Organization, bool) {
	org, ok := organization.From(r.Context())
	if !ok {
		httpjson.WriteError(w, http.StatusConflict, "organization_required", "Спершу створіть організацію")
	}
	return org, ok
}

type takenJSON struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		ID      string `json:"id"`
	} `json:"error"`
}

func (h handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var (
		ve    *domain.ValidationError
		taken *domain.NameTakenError
	)
	switch {
	case errors.As(err, &ve):
		fields := make([]httpjson.FieldError, len(ve.Fields))
		readOnly := false
		for i, f := range ve.Fields {
			fields[i] = httpjson.FieldError{Field: f.Field, Code: f.Code}
			readOnly = readOnly || (f.Field == "quantity" && f.Code == "read_only")
		}
		if readOnly {
			httpjson.WriteJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": map[string]any{
				"code":    "validation_failed",
				"message": "Кількість змінюється надходженням або списанням",
				"fields":  fields,
			}})
			return
		}
		httpjson.WriteValidation(w, fields)
	case errors.As(err, &taken):
		var body takenJSON
		body.Error.Code, body.Error.Message, body.Error.ID = "item_name_taken", "Такий товар уже є", string(taken.ID)
		httpjson.WriteJSON(w, http.StatusConflict, body)
	case errors.Is(err, domain.ErrNameTaken):
		httpjson.WriteError(w, http.StatusConflict, "item_name_taken", "Такий товар уже є")
	case errors.Is(err, domain.ErrInsufficientStock):
		httpjson.WriteError(w, http.StatusConflict, "insufficient_stock", "На складі недостатньо товару")
	case errors.Is(err, domain.ErrNotFound):
		httpjson.WriteError(w, http.StatusNotFound, "not_found", "Товар не знайдено")
	default:
		h.log.ErrorContext(r.Context(), "storage request failed", "error", err.Error())
		httpjson.WriteInternal(w)
	}
}
