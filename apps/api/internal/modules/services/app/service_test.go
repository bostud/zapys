package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/services/app"
	"github.com/bostud/zapys/apps/api/internal/modules/services/app/apptest"
	"github.com/bostud/zapys/apps/api/internal/modules/services/domain"
)

var ctx = context.Background()

const (
	orgA = domain.OrgID("org-a")
	orgB = domain.OrgID("org-b")
)

var may = app.Range{
	From: time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC),
	To:   time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC),
}

func newService(t *testing.T, usage app.UsageSource) (*app.Service, *apptest.MemRepo) {
	t.Helper()
	repo := apptest.NewMemRepo()
	svc := app.NewService(repo)
	if usage != nil {
		svc.SetUsageSource(usage)
	}
	return svc, repo
}

func create(t *testing.T, svc *app.Service, org domain.OrgID, name string, price int64, minutes int) domain.Service {
	t.Helper()
	s, err := svc.Create(ctx, org, domain.Draft{Name: name, Price: price, Duration: minutes})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestCreate_ActiveService(t *testing.T) {
	svc, _ := newService(t, nil)
	s := create(t, svc, orgA, " Манікюр ", 60000, 90)
	if !s.Active || s.Name != "Манікюр" || s.Price != 60000 || s.Duration != 90 {
		t.Fatalf("service = %+v", s)
	}
}

func TestCreate_Invalid(t *testing.T) {
	svc, _ := newService(t, nil)
	_, err := svc.Create(ctx, orgA, domain.Draft{Name: "A", Duration: 7})
	var ve *domain.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("err = %v", err)
	}
}

func TestCreate_DuplicateNameIgnoresCaseAndSpaces(t *testing.T) {
	svc, _ := newService(t, nil)
	create(t, svc, orgA, "Манікюр", 60000, 90)
	if _, err := svc.Create(ctx, orgA, domain.Draft{Name: " манікюр ", Duration: 30}); !errors.Is(err, domain.ErrNameTaken) {
		t.Fatalf("err = %v, want ErrNameTaken", err)
	}
	// Another organization may use the same name.
	create(t, svc, orgB, "Манікюр", 50000, 60)
}

func TestUpdate_Partial(t *testing.T) {
	svc, _ := newService(t, nil)
	s := create(t, svc, orgA, "Манікюр", 60000, 90)
	price := int64(65000)
	got, err := svc.Update(ctx, orgA, s.ID, app.Patch{Price: &price})
	if err != nil {
		t.Fatal(err)
	}
	if got.Price != 65000 || got.Name != "Манікюр" || got.Duration != 90 {
		t.Fatalf("updated = %+v", got)
	}
}

func TestUpdate_ValidatesAndKeepsNamesUnique(t *testing.T) {
	svc, _ := newService(t, nil)
	create(t, svc, orgA, "Манікюр", 60000, 90)
	ped := create(t, svc, orgA, "Педикюр", 70000, 60)
	name := "МАНІКЮР"
	if _, err := svc.Update(ctx, orgA, ped.ID, app.Patch{Name: &name}); !errors.Is(err, domain.ErrNameTaken) {
		t.Fatalf("rename to taken = %v", err)
	}
	same := "педикюр"
	if _, err := svc.Update(ctx, orgA, ped.ID, app.Patch{Name: &same}); err != nil {
		t.Fatalf("recasing its own name = %v", err)
	}
	bad := 3
	var ve *domain.ValidationError
	if _, err := svc.Update(ctx, orgA, ped.ID, app.Patch{Duration: &bad}); !errors.As(err, &ve) {
		t.Fatalf("bad duration = %v", err)
	}
}

func TestUpdate_OtherOrganization(t *testing.T) {
	svc, _ := newService(t, nil)
	s := create(t, svc, orgA, "Манікюр", 60000, 90)
	price := int64(1)
	if _, err := svc.Update(ctx, orgB, s.ID, app.Patch{Price: &price}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestDeactivateActivate(t *testing.T) {
	svc, _ := newService(t, nil)
	s := create(t, svc, orgA, "Педикюр", 70000, 60)
	off, err := svc.SetActive(ctx, orgA, s.ID, false)
	if err != nil || off.Active {
		t.Fatalf("deactivate = %+v %v", off, err)
	}
	on, err := svc.SetActive(ctx, orgA, s.ID, true)
	if err != nil || !on.Active {
		t.Fatalf("activate = %+v %v", on, err)
	}
}

func names(rows []app.Row) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Name
	}
	return out
}

func TestList_ActiveByDefault(t *testing.T) {
	svc, _ := newService(t, nil)
	create(t, svc, orgA, "Манікюр", 60000, 90)
	ped := create(t, svc, orgA, "Педикюр", 70000, 60)
	create(t, svc, orgB, "Чуже", 1, 5)
	if _, err := svc.SetActive(ctx, orgA, ped.ID, false); err != nil {
		t.Fatal(err)
	}
	active, err := svc.List(ctx, orgA, app.ListQuery{Range: may})
	if err != nil {
		t.Fatal(err)
	}
	if got := names(active); len(got) != 1 || got[0] != "Манікюр" {
		t.Fatalf("active = %v", got)
	}
	all, _ := svc.List(ctx, orgA, app.ListQuery{All: true, Range: may})
	if got := names(all); len(got) != 2 || got[1] != "Педикюр" || all[1].Active {
		t.Fatalf("all = %v", got)
	}
}

func TestList_NoUsageMeansZeroAndNoMostPopular(t *testing.T) {
	svc, _ := newService(t, nil)
	create(t, svc, orgA, "Манікюр", 60000, 90)
	rows, err := svc.List(ctx, orgA, app.ListQuery{Range: may})
	if err != nil {
		t.Fatal(err)
	}
	if r := rows[0]; r.Usage.Count != 0 || r.Usage.LastUsedAt != nil || r.MostPopular {
		t.Fatalf("row = %+v", r)
	}
}

func TestList_MostPopular(t *testing.T) {
	last := time.Date(2026, 5, 20, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		name   string
		counts []int
		want   []bool
	}{
		{"single maximum", []int{5, 2, 0}, []bool{true, false, false}},
		{"tie marks all", []int{4, 4, 1}, []bool{true, true, false}},
		{"all zero marks none", []int{0, 0, 0}, []bool{false, false, false}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			usage := &apptest.Usage{ByID: map[domain.ID]app.Usage{}}
			svc, _ := newService(t, usage)
			for i, n := range tc.counts {
				s := create(t, svc, orgA, string(rune('A'+i)), 100, 30)
				usage.ByID[s.ID] = app.Usage{Count: n, LastUsedAt: &last}
			}
			rows, err := svc.List(ctx, orgA, app.ListQuery{Range: may})
			if err != nil {
				t.Fatal(err)
			}
			if usage.Asked != may {
				t.Fatalf("usage asked for %+v", usage.Asked)
			}
			for i, r := range rows {
				if r.MostPopular != tc.want[i] || r.Usage.Count != tc.counts[i] {
					t.Errorf("row %d = count %d popular %v", i, r.Usage.Count, r.MostPopular)
				}
			}
		})
	}
}

func TestForBooking(t *testing.T) {
	svc, _ := newService(t, nil)
	man := create(t, svc, orgA, "Манікюр", 60000, 90)
	ped := create(t, svc, orgA, "Педикюр", 70000, 60)
	if _, err := svc.SetActive(ctx, orgA, ped.ID, false); err != nil {
		t.Fatal(err)
	}
	got, err := svc.ForBooking(ctx, orgA, man.ID)
	if err != nil || got.Price != 60000 || got.Duration != 90 {
		t.Fatalf("for booking = %+v %v", got, err)
	}
	if _, err := svc.ForBooking(ctx, orgA, ped.ID); !errors.Is(err, domain.ErrInactive) {
		t.Fatalf("inactive = %v", err)
	}
	if _, err := svc.ForBooking(ctx, orgB, man.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("other organization = %v", err)
	}
}

func TestNames_IncludeInactiveOnlyOwn(t *testing.T) {
	svc, _ := newService(t, nil)
	man := create(t, svc, orgA, "Манікюр", 60000, 90)
	ped := create(t, svc, orgA, "Педикюр", 70000, 60)
	other := create(t, svc, orgB, "Чуже", 1, 5)
	if _, err := svc.SetActive(ctx, orgA, ped.ID, false); err != nil {
		t.Fatal(err)
	}
	got, err := svc.Names(ctx, orgA, []domain.ID{man.ID, ped.ID, other.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[man.ID] != "Манікюр" || got[ped.ID] != "Педикюр" {
		t.Fatalf("names = %v", got)
	}
}
