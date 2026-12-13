// Package http exposes the service catalog endpoints (add-service-catalog
// design D2):
//
//	GET   /api/services?active=&period=&date=  list with usage in the period
//	POST  /api/services                        create
//	GET   /api/services/{id}                   one service
//	PATCH /api/services/{id}                   edit
//	POST  /api/services/{id}/deactivate        no longer offered for new records
//	POST  /api/services/{id}/activate          offered again
//
// active=true (the default) lists active services, active=false all of them.
// period defaults to month and date to today, in the organization's zone.
// The organization always comes from the request context
// (organization-data-access spec), never from the request.
package http

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/organization"
	"github.com/bostud/zapys/apps/api/internal/modules/services/app"
	"github.com/bostud/zapys/apps/api/internal/modules/services/domain"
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
	mux.HandleFunc("GET /api/services", h.list)
	mux.HandleFunc("POST /api/services", h.create)
	mux.HandleFunc("GET /api/services/{id}", h.get)
	mux.HandleFunc("PATCH /api/services/{id}", h.update)
	mux.HandleFunc("POST /api/services/{id}/deactivate", h.setActive(false))
	mux.HandleFunc("POST /api/services/{id}/activate", h.setActive(true))
}

// --- JSON shapes ---------------------------------------------------------

type serviceJSON struct {
	ID              string       `json:"id"`
	Name            string       `json:"name"`
	Price           money.Amount `json:"price"`
	DurationMinutes int          `json:"durationMinutes"`
	Active          bool         `json:"active"`
	CreatedAt       time.Time    `json:"createdAt"`
}

type usageJSON struct {
	Count        int     `json:"count"`
	LastUsedDate *string `json:"lastUsedDate"`
	MostPopular  bool    `json:"mostPopular"`
}

type rowJSON struct {
	serviceJSON
	Usage usageJSON `json:"usage"`
}

type listJSON struct {
	Items  []rowJSON    `json:"items"`
	Period period.Range `json:"period"`
}

func toService(s domain.Service, currency string) serviceJSON {
	return serviceJSON{
		ID: string(s.ID), Name: s.Name, Price: money.Of(s.Price, currency),
		DurationMinutes: s.Duration, Active: s.Active, CreatedAt: s.CreatedAt.UTC(),
	}
}

// --- input ---------------------------------------------------------------

type input struct {
	Name            *string      `json:"name"`
	Price           money.Input  `json:"price"`
	DurationMinutes httpjson.Int `json:"durationMinutes"`
}

// check returns field errors for values that cannot reach the domain. On
// create price and duration are required; on update a present null is.
func (in input) check(required bool) []httpjson.FieldError {
	var fields []httpjson.FieldError
	if fe := in.Price.Check("price", required); fe != nil {
		fields = append(fields, *fe)
	}
	if fe := in.DurationMinutes.Check("durationMinutes", required); fe != nil {
		fields = append(fields, *fe)
	}
	return fields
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
	d := domain.Draft{Price: in.Price.Value(), Duration: in.DurationMinutes.Value}
	if in.Name != nil {
		d.Name = *in.Name
	}
	s, err := h.svc.Create(r.Context(), domain.OrgID(org.ID), d)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpjson.WriteJSON(w, http.StatusCreated, toService(s, org.Currency))
}

func (h handler) get(w http.ResponseWriter, r *http.Request) {
	org, ok := orgOf(w, r)
	if !ok {
		return
	}
	s, err := h.svc.Get(r.Context(), domain.OrgID(org.ID), domain.ID(r.PathValue("id")))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpjson.WriteJSON(w, http.StatusOK, toService(s, org.Currency))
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
	patch := app.Patch{Name: in.Name}
	if in.Price.Set() {
		v := in.Price.Value()
		patch.Price = &v
	}
	if in.DurationMinutes.Set {
		patch.Duration = &in.DurationMinutes.Value
	}
	s, err := h.svc.Update(r.Context(), domain.OrgID(org.ID), domain.ID(r.PathValue("id")), patch)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpjson.WriteJSON(w, http.StatusOK, toService(s, org.Currency))
}

func (h handler) setActive(active bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		org, ok := orgOf(w, r)
		if !ok {
			return
		}
		s, err := h.svc.SetActive(r.Context(), domain.OrgID(org.ID), domain.ID(r.PathValue("id")), active)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		httpjson.WriteJSON(w, http.StatusOK, toService(s, org.Currency))
	}
}

func (h handler) list(w http.ResponseWriter, r *http.Request) {
	org, ok := orgOf(w, r)
	if !ok {
		return
	}
	v := r.URL.Query()
	var fields []httpjson.FieldError
	all := false
	if s := v.Get("active"); s != "" {
		active, err := strconv.ParseBool(s)
		if err != nil {
			fields = append(fields, httpjson.FieldError{Field: "active", Code: "invalid"})
		}
		all = !active
	}
	kind := v.Get("period")
	if kind == "" {
		kind = string(period.Month)
	}
	rng, err := period.Parse(kind, v.Get("date"), h.now(), org.Location)
	fields = append(fields, period.InvalidFields(err)...)
	if len(fields) > 0 {
		httpjson.WriteValidation(w, fields)
		return
	}
	rows, err := h.svc.List(r.Context(), domain.OrgID(org.ID), app.ListQuery{All: all, Range: app.Range{From: rng.From, To: rng.To}})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := listJSON{Items: make([]rowJSON, len(rows)), Period: rng}
	for i, row := range rows {
		u := usageJSON{Count: row.Usage.Count, MostPopular: row.MostPopular}
		if row.Usage.LastUsedAt != nil {
			d := row.Usage.LastUsedAt.In(org.Location).Format(time.DateOnly)
			u.LastUsedDate = &d
		}
		out.Items[i] = rowJSON{serviceJSON: toService(row.Service, org.Currency), Usage: u}
	}
	httpjson.WriteJSON(w, http.StatusOK, out)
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
	case errors.Is(err, domain.ErrNameTaken):
		httpjson.WriteError(w, http.StatusConflict, "service_name_taken", "Послуга з такою назвою вже є")
	case errors.Is(err, domain.ErrNotFound):
		httpjson.WriteError(w, http.StatusNotFound, "not_found", "Послугу не знайдено")
	default:
		h.log.ErrorContext(r.Context(), "services request failed", "error", err.Error())
		httpjson.WriteInternal(w)
	}
}
