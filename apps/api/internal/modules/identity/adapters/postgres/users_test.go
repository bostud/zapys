package postgres_test

import (
	"context"
	"log/slog"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bostud/zapys/apps/api/internal/modules/identity/adapters/postgres"
	"github.com/bostud/zapys/apps/api/internal/modules/identity/domain"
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
	pool, err := platformpg.NewPool(ctx, url, 4)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func profile(sub, name string) domain.Profile {
	return domain.Profile{Subject: sub, Email: sub + "@example.com", EmailVerified: true, Name: name, AvatarURL: "https://lh3.example/" + sub}
}

func TestUsers_UpsertCreatesThenRefreshes(t *testing.T) {
	users := postgres.NewUsers(migratedPool(t))

	first, err := users.Upsert(ctx, profile("google-1", "Олена Коваль"))
	if err != nil {
		t.Fatal(err)
	}
	if first.ID == "" || first.Name != "Олена Коваль" || first.Email != "google-1@example.com" || first.CreatedAt.IsZero() {
		t.Fatalf("created user = %+v", first)
	}

	p := profile("google-1", "Олена Бойко")
	p.Email, p.AvatarURL = "olena.boiko@example.com", "https://lh3.example/new"
	second, err := users.Upsert(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	if second.ID != first.ID || !second.CreatedAt.Equal(first.CreatedAt) {
		t.Fatalf("repeat sign-in changed identity: %+v vs %+v", second, first)
	}
	if second.Name != "Олена Бойко" || second.Email != "olena.boiko@example.com" || second.AvatarURL != "https://lh3.example/new" {
		t.Fatalf("profile not refreshed: %+v", second)
	}

	other, err := users.Upsert(ctx, profile("google-2", "Ірина"))
	if err != nil || other.ID == first.ID {
		t.Fatalf("another account must be another user: %+v, %v", other, err)
	}

	got, ok, err := users.Get(ctx, first.ID)
	if err != nil || !ok || got != second {
		t.Fatalf("Get = %+v, %v, %v; want %+v", got, ok, err, second)
	}
}

func TestUsers_GetUnknown(t *testing.T) {
	users := postgres.NewUsers(migratedPool(t))
	for _, id := range []domain.UserID{"00000000-0000-0000-0000-000000000000", "not-a-uuid"} {
		if _, ok, err := users.Get(ctx, id); ok || err != nil {
			t.Errorf("Get(%q) = ok %v, err %v; want not found", id, ok, err)
		}
	}
}

func TestUsers_ConcurrentFirstSignInCreatesOneUser(t *testing.T) {
	pool := migratedPool(t)
	users := postgres.NewUsers(pool)

	const n = 10
	ids := make([]domain.UserID, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			u, err := users.Upsert(ctx, profile("google-race", "Марта"))
			if err != nil {
				t.Error(err)
				return
			}
			ids[i] = u.ID
		})
	}
	wg.Wait()
	for _, id := range ids {
		if id != ids[0] {
			t.Fatalf("concurrent sign-ins produced different users: %v", ids)
		}
	}
	var rows int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM identity.users WHERE google_sub = 'google-race'").Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("rows = %d, err = %v", rows, err)
	}
}

// portal-stats spec: everyone who has signed in at least once, once.
func TestUsers_Count(t *testing.T) {
	users := postgres.NewUsers(migratedPool(t))
	check := func(step string, want int64) {
		t.Helper()
		if n, err := users.Count(ctx); err != nil || n != want {
			t.Fatalf("%s: Count = %d, %v; want %d", step, n, err, want)
		}
	}
	check("empty portal", 0)
	for _, sub := range []string{"google-1", "google-2", "google-1"} {
		if _, err := users.Upsert(ctx, profile(sub, "Олена")); err != nil {
			t.Fatal(err)
		}
	}
	check("two users, one signed in twice", 2)
}
