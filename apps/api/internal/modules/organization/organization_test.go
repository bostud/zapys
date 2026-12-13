package organization_test

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/identity"
	"github.com/bostud/zapys/apps/api/internal/modules/organization"
	platformpg "github.com/bostud/zapys/apps/api/internal/platform/postgres"
	"github.com/bostud/zapys/apps/api/internal/testinfra"
	"github.com/bostud/zapys/apps/api/migrations"
)

func TestForUser(t *testing.T) {
	ctx := context.Background()
	url, _ := testinfra.Postgres(t)
	log := slog.New(slog.DiscardHandler)
	if err := platformpg.Migrate(ctx, url, migrations.FS, log); err != nil {
		t.Fatal(err)
	}
	pool, err := platformpg.NewPool(ctx, url, 4)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	m := organization.New(organization.Deps{Postgres: pool, Log: log})
	const user = identity.UserID("6a1d7b0e-3c55-4c1f-9d0a-8f9e2b7c4d10")

	if _, err := m.ForUser(ctx, user); !errors.Is(err, organization.ErrNotFound) {
		t.Fatalf("before create: err = %v, want ErrNotFound", err)
	}

	mux := http.NewServeMux()
	m.RegisterHTTP(mux)
	req := httptest.NewRequest(http.MethodPost, "/api/organization",
		strings.NewReader(`{"name":"Студія","currency":"PLN","timezone":"Europe/Warsaw"}`))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req.WithContext(identity.WithUser(ctx, user)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", rec.Code, rec.Body)
	}

	org, err := m.ForUser(ctx, user)
	if err != nil {
		t.Fatal(err)
	}
	if org.ID == "" || org.Currency != "PLN" || org.Location == nil || org.Location.String() != "Europe/Warsaw" {
		t.Fatalf("org = %+v", org)
	}
}

func TestRequireOrganization(t *testing.T) {
	ctx := context.Background()
	url, _ := testinfra.Postgres(t)
	log := slog.New(slog.DiscardHandler)
	if err := platformpg.Migrate(ctx, url, migrations.FS, log); err != nil {
		t.Fatal(err)
	}
	pool, err := platformpg.NewPool(ctx, url, 4)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	m := organization.New(organization.Deps{Postgres: pool, Log: log})

	var seen organization.Organization
	h := m.RequireOrganization(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		org, ok := organization.From(r.Context())
		if !ok {
			t.Error("no organization in context")
		}
		seen = org
		w.WriteHeader(http.StatusNoContent)
	}))
	call := func(user identity.UserID) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/people", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req.WithContext(identity.WithUser(ctx, user)))
		return rec
	}

	const user = identity.UserID("1f6c0d4e-8a1b-4c3d-9e2f-5a6b7c8d9e01")
	rec := call(user)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"code":"organization_required"`) {
		t.Fatalf("without organization = %d %s", rec.Code, rec.Body)
	}

	mux := http.NewServeMux()
	m.RegisterHTTP(mux)
	create := httptest.NewRequest(http.MethodPost, "/api/organization", strings.NewReader(`{"name":"Студія","timezone":"America/New_York"}`))
	mux.ServeHTTP(httptest.NewRecorder(), create.WithContext(identity.WithUser(ctx, user)))

	if rec := call(user); rec.Code != http.StatusNoContent {
		t.Fatalf("with organization = %d %s", rec.Code, rec.Body)
	}
	if seen.ID == "" || seen.Currency != "UAH" || seen.Location.String() != "America/New_York" {
		t.Fatalf("context organization = %+v", seen)
	}
}

func TestWithOrgAndFrom(t *testing.T) {
	if _, ok := organization.From(context.Background()); ok {
		t.Fatal("empty context has an organization")
	}
	org := organization.Organization{ID: "o1", Currency: "EUR", Location: time.UTC}
	got, ok := organization.From(organization.WithOrg(context.Background(), org))
	if !ok || got != org {
		t.Fatalf("got %+v, %v", got, ok)
	}
}
