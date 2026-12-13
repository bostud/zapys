// Package http exposes the people endpoints (add-people design D4):
//
//	GET   /api/people?q=&archived=&cursor=&limit=  list and search
//	POST  /api/people                              create
//	GET   /api/people/{id}                         card with referrals and activity
//	PATCH /api/people/{id}                         edit
//	POST  /api/people/{id}/archive | /restore      archive, restore
//
// The organization always comes from the request context
// (organization-data-access spec), never from the request.
package http

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/organization"
	"github.com/bostud/zapys/apps/api/internal/modules/people/app"
	"github.com/bostud/zapys/apps/api/internal/modules/people/domain"
	"github.com/bostud/zapys/apps/api/internal/platform/httpjson"
	"github.com/bostud/zapys/apps/api/internal/platform/money"
)

type handler struct {
	svc *app.Service
	log *slog.Logger
}

// Register mounts the endpoints; mount them behind RequireOrganization.
func Register(mux *http.ServeMux, svc *app.Service, log *slog.Logger) {
	h := handler{svc: svc, log: log}
	mux.HandleFunc("GET /api/people", h.list)
	mux.HandleFunc("POST /api/people", h.create)
	mux.HandleFunc("GET /api/people/{id}", h.get)
	mux.HandleFunc("PATCH /api/people/{id}", h.update)
	mux.HandleFunc("POST /api/people/{id}/archive", h.archive(true))
	mux.HandleFunc("POST /api/people/{id}/restore", h.archive(false))
}

// --- JSON shapes ---------------------------------------------------------

type linkJSON struct {
	URL      string          `json:"url"`
	Platform domain.Platform `json:"platform"`
}

type personJSON struct {
	ID           string     `json:"id"`
	FullName     string     `json:"fullName"`
	Phone        *string    `json:"phone"`
	SocialLinks  []linkJSON `json:"socialLinks"`
	ReferredByID *string    `json:"referredById"`
	Archived     bool       `json:"archived"`
	CreatedAt    time.Time  `json:"createdAt"`
}

type refJSON struct {
	ID       string `json:"id"`
	FullName string `json:"fullName"`
	Archived bool   `json:"archived"`
}

type eventJSON struct {
	ID     string        `json:"id"`
	Name   string        `json:"name,omitempty"`
	Date   string        `json:"date"`
	Amount *money.Amount `json:"amount,omitempty"`
}

type activityJSON struct {
	LastService   *eventJSON `json:"lastService"`
	LastVisitDate *string    `json:"lastVisitDate"`
	LastSale      *eventJSON `json:"lastSale"`
	TotalServices int        `json:"totalServices"`
	TotalSales    int        `json:"totalSales"`
	TotalVisits   int        `json:"totalVisits"`
}

type cardJSON struct {
	personJSON
	ReferredBy *refJSON     `json:"referredBy"`
	Referrals  []refJSON    `json:"referrals"`
	Activity   activityJSON `json:"activity"`
}

type listItemJSON struct {
	ID            string  `json:"id"`
	FullName      string  `json:"fullName"`
	Phone         *string `json:"phone"`
	Archived      bool    `json:"archived"`
	LastVisitDate *string `json:"lastVisitDate"`
}

type listJSON struct {
	Items      []listItemJSON `json:"items"`
	NextCursor *string        `json:"nextCursor"`
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func toPerson(p domain.Person) personJSON {
	out := personJSON{
		ID: string(p.ID), FullName: p.FullName, Phone: optional(p.Phone),
		SocialLinks: make([]linkJSON, len(p.Links)), Archived: p.Archived(), CreatedAt: p.CreatedAt.UTC(),
	}
	for i, l := range p.Links {
		out.SocialLinks[i] = linkJSON{URL: l.URL, Platform: l.Platform}
	}
	if p.ReferredBy != nil {
		out.ReferredByID = optional(string(*p.ReferredBy))
	}
	return out
}

func toRef(r domain.Ref) refJSON {
	return refJSON{ID: string(r.ID), FullName: r.FullName, Archived: r.Archived}
}

func toEvent(e *app.Event, org organization.Organization) *eventJSON {
	if e == nil {
		return nil
	}
	out := &eventJSON{ID: e.ID, Name: e.Name, Date: e.At.In(org.Location).Format(time.RFC3339)}
	if e.Amount != nil {
		a := money.Of(*e.Amount, org.Currency)
		out.Amount = &a
	}
	return out
}

func toCard(c app.Card, org organization.Organization) cardJSON {
	loc := org.Location
	out := cardJSON{personJSON: toPerson(c.Person), Referrals: make([]refJSON, len(c.Referrals))}
	if c.ReferredBy != nil {
		ref := toRef(*c.ReferredBy)
		out.ReferredBy = &ref
	}
	for i, r := range c.Referrals {
		out.Referrals[i] = toRef(r)
	}
	out.Activity = activityJSON{
		LastService:   toEvent(c.Visits.LastService, org),
		LastSale:      toEvent(c.Sales.LastSale, org),
		TotalServices: c.Visits.TotalServices,
		TotalSales:    c.Sales.TotalSales,
		TotalVisits:   c.Visits.TotalVisits,
	}
	if c.Visits.LastVisit != nil {
		d := c.Visits.LastVisit.In(loc).Format(time.DateOnly)
		out.Activity.LastVisitDate = &d
	}
	return out
}

// --- input ---------------------------------------------------------------

// optString records whether a JSON key was present, so PATCH can tell
// "absent" from null (= clear).
type optString struct {
	Set   bool
	Value *string
}

func (o *optString) UnmarshalJSON(b []byte) error {
	o.Set = true
	return json.Unmarshal(b, &o.Value)
}

type input struct {
	FullName     *string   `json:"fullName"`
	Phone        optString `json:"phone"`
	SocialLinks  *[]string `json:"socialLinks"`
	ReferredByID optString `json:"referredById"`
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func refID(o optString) *domain.ID {
	if o.Value == nil || *o.Value == "" {
		return nil
	}
	id := domain.ID(*o.Value)
	return &id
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
	d := domain.Draft{FullName: deref(in.FullName), Phone: deref(in.Phone.Value), ReferredBy: refID(in.ReferredByID)}
	if in.SocialLinks != nil {
		d.Links = *in.SocialLinks
	}
	p, err := h.svc.Create(r.Context(), domain.OrgID(org.ID), d)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpjson.WriteJSON(w, http.StatusCreated, toPerson(p))
}

func (h handler) get(w http.ResponseWriter, r *http.Request) {
	org, ok := orgOf(w, r)
	if !ok {
		return
	}
	card, err := h.svc.Get(r.Context(), domain.OrgID(org.ID), domain.ID(r.PathValue("id")))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpjson.WriteJSON(w, http.StatusOK, toCard(card, org))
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
	patch := app.Patch{FullName: in.FullName, Links: in.SocialLinks}
	if in.Phone.Set {
		phone := deref(in.Phone.Value)
		patch.Phone = &phone
	}
	if in.ReferredByID.Set {
		patch.ReferredBy = app.SetRef(refID(in.ReferredByID))
	}
	p, err := h.svc.Update(r.Context(), domain.OrgID(org.ID), domain.ID(r.PathValue("id")), patch)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpjson.WriteJSON(w, http.StatusOK, toPerson(p))
}

func (h handler) archive(archived bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		org, ok := orgOf(w, r)
		if !ok {
			return
		}
		set := h.svc.Restore
		if archived {
			set = h.svc.Archive
		}
		p, err := set(r.Context(), domain.OrgID(org.ID), domain.ID(r.PathValue("id")))
		if err != nil {
			h.fail(w, r, err)
			return
		}
		httpjson.WriteJSON(w, http.StatusOK, toPerson(p))
	}
}

func (h handler) list(w http.ResponseWriter, r *http.Request) {
	org, ok := orgOf(w, r)
	if !ok {
		return
	}
	q, fields := parseListQuery(r)
	if len(fields) > 0 {
		httpjson.WriteValidation(w, fields)
		return
	}
	page, err := h.svc.List(r.Context(), domain.OrgID(org.ID), q)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := listJSON{Items: make([]listItemJSON, len(page.Items))}
	for i, p := range page.Items {
		out.Items[i] = listItemJSON{ID: string(p.ID), FullName: p.FullName, Phone: optional(p.Phone), Archived: p.Archived()}
		if at, ok := page.LastVisit[p.ID]; ok {
			d := at.In(org.Location).Format(time.DateOnly)
			out.Items[i].LastVisitDate = &d
		}
	}
	if page.Next != nil {
		c := encodeCursor(*page.Next)
		out.NextCursor = &c
	}
	httpjson.WriteJSON(w, http.StatusOK, out)
}

func parseListQuery(r *http.Request) (app.ListQuery, []httpjson.FieldError) {
	v := r.URL.Query()
	q := app.ListQuery{Search: v.Get("q")}
	var fields []httpjson.FieldError
	if s := v.Get("archived"); s != "" {
		b, err := strconv.ParseBool(s)
		if err != nil {
			fields = append(fields, httpjson.FieldError{Field: "archived", Code: "invalid"})
		}
		q.Archived = b
	}
	if s := v.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 {
			fields = append(fields, httpjson.FieldError{Field: "limit", Code: "invalid"})
		}
		q.Limit = n
	}
	if s := v.Get("cursor"); s != "" {
		c, err := decodeCursor(s)
		if err != nil {
			fields = append(fields, httpjson.FieldError{Field: "cursor", Code: "invalid"})
		}
		q.After = &c
	}
	return q, fields
}

type cursorJSON struct {
	N string `json:"n"`
	I string `json:"i"`
}

func encodeCursor(c app.Cursor) string {
	b, _ := json.Marshal(cursorJSON{N: c.FullName, I: string(c.ID)})
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeCursor(s string) (app.Cursor, error) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return app.Cursor{}, err
	}
	var c cursorJSON
	if err := json.Unmarshal(b, &c); err != nil || c.I == "" {
		return app.Cursor{}, errors.New("malformed cursor")
	}
	return app.Cursor{FullName: c.N, ID: domain.ID(c.I)}, nil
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
			// The domain says "links", the API "socialLinks".
			name := f.Field
			if rest, ok := strings.CutPrefix(name, "links"); ok {
				name = "socialLinks" + rest
			}
			fields[i] = httpjson.FieldError{Field: name, Code: f.Code}
		}
		httpjson.WriteValidation(w, fields)
	case errors.Is(err, domain.ErrNotFound):
		httpjson.WriteError(w, http.StatusNotFound, "not_found", "Людину не знайдено")
	default:
		h.log.ErrorContext(r.Context(), "people request failed", "error", err.Error())
		httpjson.WriteInternal(w)
	}
}
