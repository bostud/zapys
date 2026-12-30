package postgres_test

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bostud/zapys/apps/api/internal/modules/organization/adapters/postgres"
	"github.com/bostud/zapys/apps/api/internal/modules/organization/domain"
	platformpg "github.com/bostud/zapys/apps/api/internal/platform/postgres"
	"github.com/bostud/zapys/apps/api/internal/testinfra"
	"github.com/bostud/zapys/apps/api/migrations"
)

var ctx = context.Background()

func migratedPool(t *testing.T) *pgxpool.Pool {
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
	return pool
}

const owner = domain.OwnerID("0b8e5d2c-6f0e-4a63-9a54-2d4f1f1d0a11")

var lina = domain.Settings{Name: "Студія Ліна", Currency: "EUR", Timezone: "Europe/Warsaw"}

func TestOrganizations_InsertAndRead(t *testing.T) {
	repo := postgres.NewOrganizations(migratedPool(t))

	created, err := repo.Insert(ctx, owner, lina)
	if err != nil {
		t.Fatal(err)
	}
	if created.ID == "" || created.Owner != owner || created.Settings != lina || created.CreatedAt.IsZero() {
		t.Fatalf("created = %+v", created)
	}

	got, err := repo.ByOwner(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != created.ID || got.Settings != lina || !got.CreatedAt.Equal(created.CreatedAt) {
		t.Fatalf("got %+v, want %+v", got, created)
	}

	if _, err := repo.ByOwner(ctx, "5f0c3a1e-0000-4000-8000-000000000000"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("other owner: err = %v, want ErrNotFound", err)
	}
	if _, err := repo.ByOwner(ctx, "not-a-uuid"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("malformed owner: err = %v, want ErrNotFound", err)
	}
}

func TestOrganizations_SaveKeepsCurrency(t *testing.T) {
	repo := postgres.NewOrganizations(migratedPool(t))
	created, err := repo.Insert(ctx, owner, lina)
	if err != nil {
		t.Fatal(err)
	}

	changed := created
	changed.Name, changed.Timezone, changed.Currency = "Нова назва", "Europe/Berlin", "USD"
	saved, err := repo.Save(ctx, changed)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Name != "Нова назва" || saved.Timezone != "Europe/Berlin" || saved.Currency != "EUR" {
		t.Fatalf("saved = %+v", saved.Settings)
	}
	if !saved.UpdatedAt.After(created.UpdatedAt) {
		t.Fatalf("updated_at not bumped: %v → %v", created.UpdatedAt, saved.UpdatedAt)
	}
}

func TestOrganizations_ConcurrentInsertsLeaveOne(t *testing.T) {
	pool := migratedPool(t)
	repo := postgres.NewOrganizations(pool)

	const n = 8
	var (
		wg     sync.WaitGroup
		mu     sync.Mutex
		ok     int
		exists int
	)
	for range n {
		wg.Go(func() {
			_, err := repo.Insert(ctx, owner, lina)
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				ok++
			case errors.Is(err, domain.ErrExists):
				exists++
			default:
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
	wg.Wait()
	if ok != 1 || exists != n-1 {
		t.Fatalf("ok = %d, exists = %d", ok, exists)
	}
	var rows int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM organization.organizations").Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 1 {
		t.Fatalf("rows = %d, want 1", rows)
	}
}

func TestOrganizations_Count(t *testing.T) {
	repo := postgres.NewOrganizations(migratedPool(t))
	if n, err := repo.Count(ctx); err != nil || n != 0 {
		t.Fatalf("empty portal: Count = %d, %v", n, err)
	}
	for _, o := range []domain.OwnerID{owner, "5f0c3a1e-0000-4000-8000-000000000000"} {
		if _, err := repo.Insert(ctx, o, lina); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := repo.Count(ctx); err != nil || n != 2 {
		t.Fatalf("Count = %d, %v; want 2", n, err)
	}
}
