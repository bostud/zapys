// Package http exposes the calendar endpoints (add-calendar design D2, D4):
//
//	GET    /api/calendar/records?from=&to=            records starting in [from, to)
//	POST   /api/calendar/records                      create
//	PATCH  /api/calendar/records/{id}                 edit
//	POST   /api/calendar/records/{id}/cancel|restore  change status
//	DELETE /api/calendar/records/{id}                 delete for good
//	GET    /api/calendar/comparison?period=&a=&b=&sameElapsed=
//	GET    /api/calendar/summary?period=&date=        finished / upcoming in a period
//
// Times are RFC 3339; responses use the organization's zone. The comparison
// defaults to this week against the previous one, with sameElapsed on; the
// summary defaults to this week. The
// organization always comes from the request context
// (organization-data-access spec), never from the request.
package http

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/calendar/app"
	"github.com/bostud/zapys/apps/api/internal/modules/calendar/domain"
	"github.com/bostud/zapys/apps/api/internal/modules/organization"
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
	mux.HandleFunc("GET /api/calendar/records", h.list)
	mux.HandleFunc("POST /api/calendar/records", h.create)
	mux.HandleFunc("PATCH /api/calendar/records/{id}", h.update)
	mux.HandleFunc("POST /api/calendar/records/{id}/cancel", h.transition(svc.Cancel))
	mux.HandleFunc("POST /api/calendar/records/{id}/restore", h.transition(svc.Restore))
	mux.HandleFunc("DELETE /api/calendar/records/{id}", h.delete)
	mux.HandleFunc("GET /api/calendar/comparison", h.compare)
	mux.HandleFunc("GET /api/calendar/summary", h.summary)
}

// --- JSON shapes ---------------------------------------------------------

type recordJSON struct {
	ID              string        `json:"id"`
	PersonID        string        `json:"personId"`
	PersonName      string        `json:"personName"`
	ServiceID       string        `json:"serviceId"`
	ServiceName     string        `json:"serviceName"`
	StartsAt        string        `json:"startsAt"`
	EndsAt          string        `json:"endsAt"`
	DurationMinutes int           `json:"durationMinutes"`
	Price           money.Amount  `json:"price"`
	Note            string        `json:"note"`
	Status          domain.Status `json:"status"`
}

func toRecord(v app.View, org organization.Organization) recordJSON {
	return recordJSON{
		ID: string(v.ID), PersonID: string(v.PersonID), PersonName: v.PersonName,
		ServiceID: string(v.ServiceID), ServiceName: v.ServiceName,
		StartsAt:        v.StartsAt.In(org.Location).Format(time.RFC3339),
		EndsAt:          v.EndsAt().In(org.Location).Format(time.RFC3339),
		DurationMinutes: v.Duration, Price: money.Of(v.Price, org.Currency),
		Note: v.Note, Status: v.Status,
	}
}

// --- input ---------------------------------------------------------------

type input struct {
	PersonID        *string       `json:"personId"`
	ServiceID       *string       `json:"serviceId"`
	StartsAt        httpjson.Time `json:"startsAt"`
	DurationMinutes httpjson.Int  `json:"durationMinutes"`
	Price           money.Input   `json:"price"`
	Note            *string       `json:"note"`
}

// check reports values that cannot reach the use case; on create startsAt
// is required, and price and duration may be left out (the service's).
func (in input) check(create bool) []httpjson.FieldError {
	var fields []httpjson.FieldError
	for _, fe := range []*httpjson.FieldError{
		in.StartsAt.Check("startsAt", create),
		in.DurationMinutes.Check("durationMinutes", false),
		in.Price.Check("price", false),
	} {
		if fe != nil {
			fields = append(fields, *fe)
		}
	}
	return fields
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// --- handlers ------------------------------------------------------------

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
	nr := app.NewRecord{
		PersonID: domain.PersonID(deref(in.PersonID)), ServiceID: domain.ServiceID(deref(in.ServiceID)),
		StartsAt: in.StartsAt.Value, Note: deref(in.Note),
	}
	if in.DurationMinutes.Set {
		nr.Duration = &in.DurationMinutes.Value
	}
	if in.Price.Set() {
		price := in.Price.Value()
		nr.Price = &price
	}
	v, err := h.svc.Create(r.Context(), domain.OrgID(org.ID), nr)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpjson.WriteJSON(w, http.StatusCreated, toRecord(v, org))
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
	var p app.Patch
	if in.PersonID != nil {
		id := domain.PersonID(*in.PersonID)
		p.PersonID = &id
	}
	if in.ServiceID != nil {
		id := domain.ServiceID(*in.ServiceID)
		p.ServiceID = &id
	}
	if in.StartsAt.Set {
		p.StartsAt = &in.StartsAt.Value
	}
	if in.DurationMinutes.Set {
		p.Duration = &in.DurationMinutes.Value
	}
	if in.Price.Set() {
		price := in.Price.Value()
		p.Price = &price
	}
	p.Note = in.Note
	v, err := h.svc.Update(r.Context(), domain.OrgID(org.ID), domain.ID(r.PathValue("id")), p)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpjson.WriteJSON(w, http.StatusOK, toRecord(v, org))
}

func (h handler) transition(do func(context.Context, domain.OrgID, domain.ID) (app.View, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		org, ok := orgOf(w, r)
		if !ok {
			return
		}
		v, err := do(r.Context(), domain.OrgID(org.ID), domain.ID(r.PathValue("id")))
		if err != nil {
			h.fail(w, r, err)
			return
		}
		httpjson.WriteJSON(w, http.StatusOK, toRecord(v, org))
	}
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

func (h handler) list(w http.ResponseWriter, r *http.Request) {
	org, ok := orgOf(w, r)
	if !ok {
		return
	}
	v := r.URL.Query()
	var fields []httpjson.FieldError
	parse := func(name string) time.Time {
		s := v.Get(name)
		if s == "" {
			fields = append(fields, httpjson.FieldError{Field: name, Code: "required"})
			return time.Time{}
		}
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			fields = append(fields, httpjson.FieldError{Field: name, Code: "invalid"})
		}
		return t
	}
	rg := domain.Range{From: parse("from"), To: parse("to")}
	if len(fields) > 0 {
		httpjson.WriteValidation(w, fields)
		return
	}
	views, err := h.svc.ListRange(r.Context(), domain.OrgID(org.ID), rg)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	items := make([]recordJSON, len(views))
	for i, view := range views {
		items[i] = toRecord(view, org)
	}
	httpjson.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// --- comparison ----------------------------------------------------------

type diffJSON struct {
	Abs     int64    `json:"abs"`
	Percent *float64 `json:"percent"`
}

type moneyDiffJSON struct {
	Abs     money.Amount `json:"abs"`
	Percent *float64     `json:"percent"`
}

type metricsJSON struct {
	Records      int          `json:"records"`
	People       int          `json:"people"`
	Revenue      money.Amount `json:"revenue"`
	AverageCheck money.Amount `json:"averageCheck"`
	Cancelled    int          `json:"cancelled"`
}

type periodJSON struct {
	From    string      `json:"from"`
	To      string      `json:"to"`
	Metrics metricsJSON `json:"metrics"`
}

type totalsJSON struct {
	Records int          `json:"records"`
	Revenue money.Amount `json:"revenue"`
}

type serviceRowJSON struct {
	ID   string     `json:"id"`
	Name string     `json:"name"`
	A    totalsJSON `json:"a"`
	B    totalsJSON `json:"b"`
	Diff struct {
		Records diffJSON      `json:"records"`
		Revenue moneyDiffJSON `json:"revenue"`
	} `json:"diff"`
}

type comparisonJSON struct {
	Period      period.Kind `json:"period"`
	SameElapsed bool        `json:"sameElapsed"`
	A           periodJSON  `json:"a"`
	B           periodJSON  `json:"b"`
	Diff        struct {
		Records      diffJSON      `json:"records"`
		People       diffJSON      `json:"people"`
		Revenue      moneyDiffJSON `json:"revenue"`
		AverageCheck moneyDiffJSON `json:"averageCheck"`
		Cancelled    diffJSON      `json:"cancelled"`
	} `json:"diff"`
	Services []serviceRowJSON `json:"services"`
}

// comparisonKinds are the modes of the comparison tab.
var comparisonKinds = map[period.Kind]bool{period.Day: true, period.Week: true, period.Month: true}

func (h handler) compare(w http.ResponseWriter, r *http.Request) {
	org, ok := orgOf(w, r)
	if !ok {
		return
	}
	v := r.URL.Query()
	now := h.now()
	var fields []httpjson.FieldError
	kind := period.Week
	if s := v.Get("period"); s != "" {
		k, ok := period.ParseKind(s)
		if !ok || !comparisonKinds[k] {
			fields = append(fields, httpjson.FieldError{Field: "period", Code: "invalid"})
		}
		kind = k
	}
	sameElapsed := true
	if s := v.Get("sameElapsed"); s != "" {
		b, err := strconv.ParseBool(s)
		if err != nil {
			fields = append(fields, httpjson.FieldError{Field: "sameElapsed", Code: "invalid"})
		}
		sameElapsed = b
	}
	if len(fields) > 0 {
		httpjson.WriteValidation(w, fields)
		return
	}
	pick := func(name string, fallback period.Range) period.Range {
		s := v.Get(name)
		if s == "" {
			return fallback
		}
		rg, err := period.Parse(string(kind), s, now, org.Location)
		if err != nil {
			fields = append(fields, httpjson.FieldError{Field: name, Code: "invalid"})
		}
		return rg
	}
	a := pick("a", period.Containing(kind, now, org.Location))
	b := pick("b", a.Previous())
	if len(fields) > 0 {
		httpjson.WriteValidation(w, fields)
		return
	}
	c, err := h.svc.Compare(r.Context(), domain.OrgID(org.ID),
		domain.Range{From: a.From, To: a.To}, domain.Range{From: b.From, To: b.To}, sameElapsed)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpjson.WriteJSON(w, http.StatusOK, toComparison(c, kind, org))
}

func toComparison(c app.Comparison, kind period.Kind, org organization.Organization) comparisonJSON {
	amount := func(minor int64) money.Amount { return money.Of(minor, org.Currency) }
	diff := func(d domain.Diff) diffJSON { return diffJSON{Abs: d.Abs, Percent: d.Percent} }
	moneyDiff := func(d domain.Diff) moneyDiffJSON { return moneyDiffJSON{Abs: amount(d.Abs), Percent: d.Percent} }
	at := func(t time.Time) string { return t.In(org.Location).Format(time.RFC3339) }
	metrics := func(m domain.Metrics) metricsJSON {
		return metricsJSON{Records: m.Records, People: m.People, Revenue: amount(m.Revenue),
			AverageCheck: amount(m.AverageCheck()), Cancelled: m.Cancelled}
	}
	out := comparisonJSON{
		Period: kind, SameElapsed: c.Trimmed,
		A:        periodJSON{From: at(c.A.From), To: at(c.A.To), Metrics: metrics(c.MetricsA)},
		B:        periodJSON{From: at(c.B.From), To: at(c.B.To), Metrics: metrics(c.MetricsB)},
		Services: make([]serviceRowJSON, len(c.Services)),
	}
	out.Diff.Records = diff(c.Diff.Records)
	out.Diff.People = diff(c.Diff.People)
	out.Diff.Revenue = moneyDiff(c.Diff.Revenue)
	out.Diff.AverageCheck = moneyDiff(c.Diff.AverageCheck)
	out.Diff.Cancelled = diff(c.Diff.Cancelled)
	for i, s := range c.Services {
		row := serviceRowJSON{
			ID: string(s.ID), Name: s.Name,
			A: totalsJSON{Records: s.A.Records, Revenue: amount(s.A.Revenue)},
			B: totalsJSON{Records: s.B.Records, Revenue: amount(s.B.Revenue)},
		}
		row.Diff.Records = diff(s.Records)
		row.Diff.Revenue = moneyDiff(s.Revenue)
		out.Services[i] = row
	}
	return out
}

type splitJSON struct {
	Finished int64 `json:"finished"`
	Upcoming int64 `json:"upcoming"`
}

type summaryJSON struct {
	Period  period.Range `json:"period"`
	Records splitJSON    `json:"records"`
	Revenue struct {
		Finished money.Amount `json:"finished"`
		Upcoming money.Amount `json:"upcoming"`
	} `json:"revenue"`
	People struct {
		Finished int `json:"finished"`
		Planned  int `json:"planned"`
	} `json:"people"`
}

// summary: the calendar-summary of a period (reporting-periods), this week
// by default.
func (h handler) summary(w http.ResponseWriter, r *http.Request) {
	org, ok := orgOf(w, r)
	if !ok {
		return
	}
	v := r.URL.Query()
	kind := v.Get("period")
	if kind == "" {
		kind = string(period.Week)
	}
	rng, err := period.Parse(kind, v.Get("date"), h.now(), org.Location)
	if fields := period.InvalidFields(err); len(fields) > 0 {
		httpjson.WriteValidation(w, fields)
		return
	}
	sum, err := h.svc.Summary(r.Context(), domain.OrgID(org.ID), domain.Range{From: rng.From, To: rng.To})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := summaryJSON{Period: rng, Records: splitJSON(sum.Records)}
	out.Revenue.Finished = money.Of(sum.Revenue.Finished, org.Currency)
	out.Revenue.Upcoming = money.Of(sum.Revenue.Upcoming, org.Currency)
	out.People.Finished, out.People.Planned = sum.People.Finished, sum.People.Planned
	httpjson.WriteJSON(w, http.StatusOK, out)
}

// --- errors --------------------------------------------------------------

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
		httpjson.WriteError(w, http.StatusNotFound, "not_found", "Запис не знайдено")
	case errors.Is(err, domain.ErrStatus):
		httpjson.WriteError(w, http.StatusConflict, "invalid_status", "Запис уже має цей статус")
	default:
		h.log.ErrorContext(r.Context(), "calendar request failed", "error", err.Error())
		httpjson.WriteInternal(w)
	}
}
