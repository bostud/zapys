package postgres_test

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bostud/zapys/apps/api/internal/modules/services/adapters/postgres"
	"github.com/bostud/zapys/apps/api/internal/modules/services/domain"
	platformpg "github.com/bostud/zapys/apps/api/internal/platform/postgres"
	"github.com/bostud/zapys/apps/api/internal/testinfra"
	"github.com/bostud/zapys/apps/api/migrations"
)

var ctx = context.Background()

func setup(t *testing.T) (*postgres.Services, *pgxpool.Pool, domain.OrgID, domain.OrgID) {
	t.Helper()
	url, _ := testinfra.Postgres(t)
	if err := platformpg.Migrate(ctx, url, migrations.FS, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := platformpg.NewPool(ctx, url, 8)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	a, b := testinfra.TwoOrganizations(t)
	return postgres.NewServices(pool), pool, domain.OrgID(a.ID), domain.OrgID(b.ID)
}

func insert(t *testing.T, repo *postgres.Services, org domain.OrgID, name string) domain.Service {
	t.Helper()
	s, err := repo.Insert(ctx, org, domain.Details{Name: name, Price: 60000, Duration: 90})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func names(list []domain.Service) []string {
	out := make([]string, len(list))
	for i, s := range list {
		out[i] = s.Name
	}
	return out
}

func TestServices_CRUD(t *testing.T) {
	repo, _, org, _ := setup(t)
	man := insert(t, repo, org, "Манікюр")
	if man.ID == "" || man.Org != org || !man.Active || man.Price != 60000 || man.Duration != 90 || man.CreatedAt.IsZero() {
		t.Fatalf("inserted = %+v", man)
	}
	got, err := repo.Get(ctx, org, man.ID)
	if err != nil || got.Name != "Манікюр" {
		t.Fatalf("get = %+v %v", got, err)
	}
	got.Price, got.Duration, got.Active, got.Name = 65000, 60, false, "Манікюр класичний"
	saved, err := repo.Save(ctx, got)
	if err != nil || saved.Price != 65000 || saved.Duration != 60 || saved.Active || saved.Name != "Манікюр класичний" {
		t.Fatalf("save = %+v %v", saved, err)
	}
	if !saved.UpdatedAt.After(man.UpdatedAt) {
		t.Errorf("updated_at not advanced")
	}
	if _, err := repo.Get(ctx, org, "not-a-uuid"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("bad id = %v", err)
	}
	if _, err := repo.Get(ctx, org, domain.ID(testinfra.NewUUID())); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("unknown id = %v", err)
	}
}

func TestServices_ListOrderAndFilter(t *testing.T) {
	repo, _, org, _ := setup(t)
	for _, n := range []string{"Стрижка", "Єлочка", "Арома", "Ґель"} {
		insert(t, repo, org, n)
	}
	off := insert(t, repo, org, "Ілюзія")
	off.Active = false
	if _, err := repo.Save(ctx, off); err != nil {
		t.Fatal(err)
	}
	all, err := repo.List(ctx, org, false)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Арома", "Ґель", "Єлочка", "Ілюзія", "Стрижка"}
	if got := names(all); len(got) != len(want) || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] || got[3] != want[3] {
		t.Fatalf("all = %v, want %v", got, want)
	}
	active, _ := repo.List(ctx, org, true)
	if len(active) != 4 {
		t.Fatalf("active = %v", names(active))
	}
}

func TestServices_NameUniquePerOrganization(t *testing.T) {
	repo, _, org, other := setup(t)
	insert(t, repo, org, "Манікюр")
	if _, err := repo.Insert(ctx, org, domain.Details{Name: "манікюр", Price: 1, Duration: 5}); !errors.Is(err, domain.ErrNameTaken) {
		t.Fatalf("duplicate insert = %v", err)
	}
	ped := insert(t, repo, org, "Педикюр")
	ped.Name = "МАНІКЮР"
	if _, err := repo.Save(ctx, ped); !errors.Is(err, domain.ErrNameTaken) {
		t.Fatalf("duplicate save = %v", err)
	}
	insert(t, repo, other, "Манікюр")
}

func TestServices_NameUniqueUnderConcurrentInserts(t *testing.T) {
	repo, _, org, _ := setup(t)
	const n = 8
	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := range n {
		wg.Go(func() {
			_, errs[i] = repo.Insert(ctx, org, domain.Details{Name: "Манікюр", Price: 1, Duration: 5})
		})
	}
	wg.Wait()
	ok, taken := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, domain.ErrNameTaken):
			taken++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if ok != 1 || taken != n-1 {
		t.Fatalf("ok=%d taken=%d", ok, taken)
	}
}

func TestServices_ChecksAreTheLastLine(t *testing.T) {
	_, pool, org, _ := setup(t)
	for _, q := range []string{
		`INSERT INTO services.services (organization_id, name, name_key, price_minor, duration_minutes) VALUES ($1, 'A', 'a', -1, 30)`,
		`INSERT INTO services.services (organization_id, name, name_key, price_minor, duration_minutes) VALUES ($1, 'B', 'b', 0, 7)`,
		`INSERT INTO services.services (organization_id, name, name_key, price_minor, duration_minutes) VALUES ($1, 'C', 'c', 0, 725)`,
	} {
		if _, err := pool.Exec(ctx, q, string(org)); err == nil {
			t.Errorf("accepted: %s", q)
		}
	}
}

func TestServices_TwoOrganizations(t *testing.T) {
	repo, _, a, b := setup(t)
	theirs := insert(t, repo, b, "Чужа послуга")
	if _, err := repo.Get(ctx, a, theirs.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("get other's = %v", err)
	}
	list, _ := repo.List(ctx, a, false)
	if len(list) != 0 {
		t.Fatalf("list sees other's: %v", names(list))
	}
	theirs.Org = a
	theirs.Price = 1
	if _, err := repo.Save(ctx, theirs); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("save other's = %v", err)
	}
	byIDs, _ := repo.ByIDs(ctx, a, []domain.ID{theirs.ID})
	if len(byIDs) != 0 {
		t.Fatalf("by ids sees other's")
	}
}

func TestServices_ByIDs(t *testing.T) {
	repo, _, org, _ := setup(t)
	man := insert(t, repo, org, "Манікюр")
	ped := insert(t, repo, org, "Педикюр")
	got, err := repo.ByIDs(ctx, org, []domain.ID{man.ID, ped.ID, "bad", domain.ID(testinfra.NewUUID())})
	if err != nil || len(got) != 2 {
		t.Fatalf("by ids = %v %v", names(got), err)
	}
	if got, err := repo.ByIDs(ctx, org, nil); err != nil || len(got) != 0 {
		t.Fatalf("empty = %v %v", got, err)
	}
}
