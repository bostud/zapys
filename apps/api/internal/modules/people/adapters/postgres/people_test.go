package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bostud/zapys/apps/api/internal/modules/people/adapters/postgres"
	"github.com/bostud/zapys/apps/api/internal/modules/people/app"
	"github.com/bostud/zapys/apps/api/internal/modules/people/domain"
	platformpg "github.com/bostud/zapys/apps/api/internal/platform/postgres"
	"github.com/bostud/zapys/apps/api/internal/testinfra"
	"github.com/bostud/zapys/apps/api/migrations"
)

var ctx = context.Background()

func setup(t *testing.T) (*postgres.People, *pgxpool.Pool, domain.OrgID, domain.OrgID) {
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
	a, b := testinfra.TwoOrganizations(t)
	return postgres.NewPeople(pool), pool, domain.OrgID(a.ID), domain.OrgID(b.ID)
}

func insert(t *testing.T, repo *postgres.People, org domain.OrgID, p domain.Profile) domain.Person {
	t.Helper()
	person, err := repo.Insert(ctx, org, p)
	if err != nil {
		t.Fatal(err)
	}
	return person
}

func names(page app.Page) []string {
	out := make([]string, len(page.Items))
	for i, p := range page.Items {
		out[i] = p.FullName
	}
	return out
}

func TestPeople_CRUD(t *testing.T) {
	repo, _, org, _ := setup(t)
	olena := insert(t, repo, org, domain.Profile{
		FullName: "Олена Коваль", Phone: "+380671234567",
		Links: []domain.SocialLink{{URL: "https://instagram.com/olena.k", Platform: domain.Instagram}},
	})
	if olena.ID == "" || olena.Org != org || olena.CreatedAt.IsZero() || olena.Archived() {
		t.Fatalf("inserted = %+v", olena)
	}

	got, err := repo.Get(ctx, org, olena.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Phone != "+380671234567" || len(got.Links) != 1 || got.Links[0].Platform != domain.Instagram {
		t.Fatalf("got = %+v", got)
	}

	irina := insert(t, repo, org, domain.Profile{FullName: "Ірина Бойко", ReferredBy: &olena.ID})
	updated, err := repo.Update(ctx, org, irina.ID, domain.Profile{FullName: "Ірина Бойко-Лис", ReferredBy: &olena.ID})
	if err != nil || updated.FullName != "Ірина Бойко-Лис" || *updated.ReferredBy != olena.ID || updated.Links == nil {
		t.Fatalf("updated = %+v, %v", updated, err)
	}

	refs, err := repo.Referrals(ctx, org, olena.ID)
	if err != nil || len(refs) != 1 || refs[0].ID != irina.ID {
		t.Fatalf("referrals = %+v, %v", refs, err)
	}

	archived, err := repo.SetArchived(ctx, org, olena.ID, true)
	if err != nil || !archived.Archived() {
		t.Fatalf("archive = %+v, %v", archived, err)
	}
	byID, _ := repo.Refs(ctx, org, []domain.ID{olena.ID, irina.ID, "not-a-uuid"})
	if len(byID) != 2 || !byID[olena.ID].Archived || byID[irina.ID].FullName != "Ірина Бойко-Лис" {
		t.Fatalf("refs = %+v", byID)
	}
	restored, _ := repo.SetArchived(ctx, org, olena.ID, false)
	if restored.Archived() {
		t.Fatal("not restored")
	}

	for _, id := range []domain.ID{"5f0c3a1e-0000-4000-8000-000000000000", "not-a-uuid"} {
		if _, err := repo.Get(ctx, org, id); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("Get(%s) = %v", id, err)
		}
	}
}

func TestPeople_NoSelfReferral(t *testing.T) {
	repo, _, org, _ := setup(t)
	p := insert(t, repo, org, domain.Profile{FullName: "Олена"})
	if _, err := repo.Update(ctx, org, p.ID, domain.Profile{FullName: "Олена", ReferredBy: &p.ID}); err == nil {
		t.Fatal("database accepted a self referral")
	}
}

func TestPeople_ReferralAcrossOrganizationsIsRejected(t *testing.T) {
	repo, _, a, b := setup(t)
	stranger := insert(t, repo, b, domain.Profile{FullName: "Чужа"})
	if _, err := repo.Insert(ctx, a, domain.Profile{FullName: "Ірина", ReferredBy: &stranger.ID}); err == nil {
		t.Fatal("database accepted a referrer from another organization")
	}
}

func TestPeople_Search(t *testing.T) {
	repo, _, org, _ := setup(t)
	insert(t, repo, org, domain.Profile{FullName: "Олена Коваль", Phone: "+380671234567"})
	insert(t, repo, org, domain.Profile{FullName: "Ірина Бойко", Phone: "+380509876543"})
	insert(t, repo, org, domain.Profile{FullName: "Марта 100%_\\"})

	cases := map[string][]string{
		"кова":         {"Олена Коваль"},
		"КОВА":         {"Олена Коваль"},
		"4567":         {"Олена Коваль"},
		"067 123 45":   {"Олена Коваль"},
		"+38050":       {"Ірина Бойко"},
		"%":            {"Марта 100%_\\"},
		"_":            {"Марта 100%_\\"},
		"\\":           {"Марта 100%_\\"},
		"нікого немає": {},
	}
	for q, want := range cases {
		page, err := repo.List(ctx, org, app.ListQuery{Search: q, Limit: 50})
		if err != nil {
			t.Fatal(err)
		}
		if fmt.Sprint(names(page)) != fmt.Sprint(want) {
			t.Errorf("search %q = %v, want %v", q, names(page), want)
		}
	}
}

func TestPeople_UkrainianOrderAndArchiveFilter(t *testing.T) {
	repo, _, org, _ := setup(t)
	for _, n := range []string{"Ярослав", "Їжак", "Ґанна", "Андрій", "Євген", "Іван", "Гнат", "Борис", "ївга"} {
		insert(t, repo, org, domain.Profile{FullName: n})
	}
	archived := insert(t, repo, org, domain.Profile{FullName: "Архівна"})
	_, _ = repo.SetArchived(ctx, org, archived.ID, true)

	page, err := repo.List(ctx, org, app.ListQuery{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	want := "[Андрій Борис Гнат Ґанна Євген Іван ївга Їжак Ярослав]"
	if got := fmt.Sprint(names(page)); got != want {
		t.Fatalf("order = %s, want %s", got, want)
	}

	page, _ = repo.List(ctx, org, app.ListQuery{Archived: true, Limit: 50})
	if fmt.Sprint(names(page)) != "[Архівна]" {
		t.Fatalf("archived = %v", names(page))
	}
}

func TestPeople_KeysetPagination(t *testing.T) {
	repo, _, org, _ := setup(t)
	for i := range 120 {
		// Duplicate names on purpose: the id breaks ties.
		insert(t, repo, org, domain.Profile{FullName: fmt.Sprintf("Людина %02d", i/2)})
	}
	seen := map[domain.ID]bool{}
	var cursor *app.Cursor
	pages := 0
	for {
		page, err := repo.List(ctx, org, app.ListQuery{After: cursor, Limit: 50})
		if err != nil {
			t.Fatal(err)
		}
		pages++
		for _, p := range page.Items {
			if seen[p.ID] {
				t.Fatalf("duplicate %s on page %d", p.ID, pages)
			}
			seen[p.ID] = true
		}
		if page.Next == nil {
			break
		}
		cursor = page.Next
	}
	if len(seen) != 120 || pages != 3 {
		t.Fatalf("seen %d people in %d pages", len(seen), pages)
	}
}

// organization-data-access: B's people are invisible from A everywhere.
func TestPeople_TwoOrganizations(t *testing.T) {
	repo, _, a, b := setup(t)
	mine := insert(t, repo, a, domain.Profile{FullName: "Олена A", Phone: "+380671234567"})
	theirs := insert(t, repo, b, domain.Profile{FullName: "Олена B", Phone: "+380671234567"})
	_ = mine

	page, _ := repo.List(ctx, a, app.ListQuery{Limit: 50})
	if fmt.Sprint(names(page)) != "[Олена A]" {
		t.Fatalf("list = %v", names(page))
	}
	page, _ = repo.List(ctx, a, app.ListQuery{Search: "4567", Limit: 50})
	if fmt.Sprint(names(page)) != "[Олена A]" {
		t.Fatalf("search = %v", names(page))
	}
	if _, err := repo.Get(ctx, a, theirs.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("get = %v", err)
	}
	if _, err := repo.Update(ctx, a, theirs.ID, domain.Profile{FullName: "x"}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("update = %v", err)
	}
	if _, err := repo.SetArchived(ctx, a, theirs.ID, true); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("archive = %v", err)
	}
	if refs, _ := repo.Refs(ctx, a, []domain.ID{theirs.ID}); len(refs) != 0 {
		t.Fatalf("refs = %v", refs)
	}
}
