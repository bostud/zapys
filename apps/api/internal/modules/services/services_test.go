package services_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/organization"
	"github.com/bostud/zapys/apps/api/internal/modules/services"
	platformpg "github.com/bostud/zapys/apps/api/internal/platform/postgres"
	"github.com/bostud/zapys/apps/api/internal/testinfra"
	"github.com/bostud/zapys/apps/api/migrations"
)

type usage struct{ got services.Range }

func (u *usage) ForServices(_ context.Context, _ string, ids []string, r services.Range) (map[string]services.Usage, error) {
	u.got = r
	return map[string]services.Usage{ids[0]: {Count: 3}}, nil
}

func TestFacade(t *testing.T) {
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
	m := services.New(services.Deps{Postgres: pool, Log: log})
	a, b := testinfra.TwoOrganizations(t)

	mux := http.NewServeMux()
	m.RegisterHTTP(mux)
	do := func(org organization.Organization, method, target, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, target, strings.NewReader(body))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req.WithContext(organization.WithOrg(ctx, org)))
		return rec
	}
	create := func(body string) string {
		rec := do(a, http.MethodPost, "/api/services", body)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create = %d %s", rec.Code, rec.Body)
		}
		var v struct{ ID string }
		_ = json.Unmarshal(rec.Body.Bytes(), &v)
		return v.ID
	}
	man := create(`{"name":"Манікюр","price":60000,"durationMinutes":90}`)
	ped := create(`{"name":"Педикюр","price":70000,"durationMinutes":60}`)
	do(a, http.MethodPost, "/api/services/"+ped+"/deactivate", "")

	got, err := m.ForBooking(ctx, a.ID, man)
	if err != nil || got.Name != "Манікюр" || got.Price != 60000 || got.Duration != 90 {
		t.Fatalf("for booking = %+v %v", got, err)
	}
	if _, err := m.ForBooking(ctx, a.ID, ped); !errors.Is(err, services.ErrInactive) {
		t.Fatalf("inactive = %v", err)
	}
	if _, err := m.ForBooking(ctx, b.ID, man); !errors.Is(err, services.ErrNotFound) {
		t.Fatalf("other organization = %v", err)
	}

	names, err := m.Names(ctx, a.ID, []string{man, ped, "bad"})
	if err != nil || len(names) != 2 || names[ped] != "Педикюр" {
		t.Fatalf("names = %v %v", names, err)
	}
	if names, _ := m.Names(ctx, b.ID, []string{man}); len(names) != 0 {
		t.Fatalf("names from B = %v", names)
	}

	u := &usage{}
	m.SetUsageSource(u)
	rec := do(a, http.MethodGet, "/api/services?period=week&date=2026-05-13", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"count":3`) {
		t.Fatalf("list with usage = %d %s", rec.Code, rec.Body)
	}
	if want := time.Date(2026, 5, 10, 21, 0, 0, 0, time.UTC); !u.got.From.Equal(want) {
		t.Fatalf("usage range from %v, want %v", u.got.From, want)
	}
}
