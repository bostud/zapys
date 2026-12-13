// Package http exposes the organization endpoints:
//
//	POST  /api/organization  create the user's single organization
//	GET   /api/organization  the user's organization
//	PATCH /api/organization  change name and/or time zone
package http

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/identity"
	"github.com/bostud/zapys/apps/api/internal/modules/organization/app"
	"github.com/bostud/zapys/apps/api/internal/modules/organization/domain"
	"github.com/bostud/zapys/apps/api/internal/platform/httpjson"
)

type handler struct {
	svc *app.Service
	log *slog.Logger
}

// Register mounts the endpoints; mount them behind identity.RequireUser.
func Register(mux *http.ServeMux, svc *app.Service, log *slog.Logger) {
	h := handler{svc: svc, log: log}
	mux.HandleFunc("POST /api/organization", h.create)
	mux.HandleFunc("GET /api/organization", h.get)
	mux.HandleFunc("PATCH /api/organization", h.update)
}

type organizationJSON struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Currency  string    `json:"currency"`
	Timezone  string    `json:"timezone"`
	CreatedAt time.Time `json:"createdAt"`
}

func toJSON(o domain.Organization) organizationJSON {
	return organizationJSON{ID: string(o.ID), Name: o.Name, Currency: o.Currency, Timezone: o.Timezone, CreatedAt: o.CreatedAt.UTC()}
}

func (h handler) create(w http.ResponseWriter, r *http.Request) {
	owner, ok := ownerOf(w, r)
	if !ok {
		return
	}
	var in struct {
		Name     string  `json:"name"`
		Currency *string `json:"currency"`
		Timezone *string `json:"timezone"`
	}
	if !httpjson.Decode(w, r, &in) {
		return
	}
	org, err := h.svc.Create(r.Context(), owner, domain.CreateInput{Name: in.Name, Currency: in.Currency, Timezone: in.Timezone})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpjson.WriteJSON(w, http.StatusCreated, toJSON(org))
}

func (h handler) get(w http.ResponseWriter, r *http.Request) {
	owner, ok := ownerOf(w, r)
	if !ok {
		return
	}
	org, err := h.svc.Get(r.Context(), owner)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpjson.WriteJSON(w, http.StatusOK, toJSON(org))
}

func (h handler) update(w http.ResponseWriter, r *http.Request) {
	owner, ok := ownerOf(w, r)
	if !ok {
		return
	}
	var in struct {
		Name     *string `json:"name"`
		Timezone *string `json:"timezone"`
		Currency *string `json:"currency"`
	}
	if !httpjson.Decode(w, r, &in) {
		return
	}
	org, err := h.svc.Update(r.Context(), owner, domain.UpdateInput{Name: in.Name, Timezone: in.Timezone, Currency: in.Currency})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpjson.WriteJSON(w, http.StatusOK, toJSON(org))
}

func ownerOf(w http.ResponseWriter, r *http.Request) (domain.OwnerID, bool) {
	user, ok := identity.UserFrom(r.Context())
	if !ok {
		httpjson.WriteError(w, http.StatusUnauthorized, "unauthenticated", "Потрібно увійти")
		return "", false
	}
	return domain.OwnerID(user), true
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
	case errors.Is(err, domain.ErrExists):
		httpjson.WriteError(w, http.StatusConflict, "organization_exists", "Організацію вже створено")
	case errors.Is(err, domain.ErrNotFound):
		httpjson.WriteError(w, http.StatusNotFound, "organization_not_found", "Організацію ще не створено")
	default:
		h.log.ErrorContext(r.Context(), "organization request failed", "error", err.Error())
		httpjson.WriteInternal(w)
	}
}
