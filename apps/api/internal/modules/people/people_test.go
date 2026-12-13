package people_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bostud/zapys/apps/api/internal/modules/organization"
	"github.com/bostud/zapys/apps/api/internal/modules/people"
	platformpg "github.com/bostud/zapys/apps/api/internal/platform/postgres"
	"github.com/bostud/zapys/apps/api/internal/testinfra"
	"github.com/bostud/zapys/apps/api/migrations"
)

func TestFacade_ExistsAndNames(t *testing.T) {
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
	m := people.New(people.Deps{Postgres: pool, Log: log})
	a, b := testinfra.TwoOrganizations(t)

	mux := http.NewServeMux()
	m.RegisterHTTP(mux)
	create := func(org organization.Organization, body string) string {
		req := httptest.NewRequest(http.MethodPost, "/api/people", strings.NewReader(body))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req.WithContext(organization.WithOrg(ctx, org)))
		if rec.Code != http.StatusCreated {
			t.Fatalf("create = %d %s", rec.Code, rec.Body)
		}
		var v struct{ ID string }
		_ = json.Unmarshal(rec.Body.Bytes(), &v)
		return v.ID
	}
	olena := create(a, `{"fullName":"Олена Коваль"}`)
	marta := create(a, `{"fullName":"Марта Лис"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/people/"+marta+"/archive", nil)
	mux.ServeHTTP(httptest.NewRecorder(), req.WithContext(organization.WithOrg(ctx, a)))

	if active, err := m.Exists(ctx, a.ID, olena); err != nil || !active {
		t.Fatalf("olena: %v %v", active, err)
	}
	if active, err := m.Exists(ctx, a.ID, marta); err != nil || active {
		t.Fatalf("archived marta: %v %v", active, err)
	}
	if _, err := m.Exists(ctx, b.ID, olena); !errors.Is(err, people.ErrNotFound) {
		t.Fatalf("other org: %v", err)
	}
	if _, err := m.Exists(ctx, a.ID, "not-a-uuid"); !errors.Is(err, people.ErrNotFound) {
		t.Fatalf("malformed id: %v", err)
	}

	names, err := m.Names(ctx, a.ID, []string{olena, marta, "nope"})
	if err != nil || len(names) != 2 || names[olena] != "Олена Коваль" || names[marta] != "Марта Лис" {
		t.Fatalf("names = %v, %v", names, err)
	}
	if names, _ := m.Names(ctx, b.ID, []string{olena}); len(names) != 0 {
		t.Fatalf("other org names = %v", names)
	}
}
