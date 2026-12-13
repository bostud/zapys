package app_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/people/app"
	"github.com/bostud/zapys/apps/api/internal/modules/people/domain"
)

func ptr[T any](v T) *T { return &v }

func fieldCode(t *testing.T, err error, field string) string {
	t.Helper()
	var ve *domain.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("want ValidationError, got %v", err)
	}
	for _, f := range ve.Fields {
		if f.Field == field {
			return f.Code
		}
	}
	t.Fatalf("no field %s in %v", field, ve.Fields)
	return ""
}

func TestCreate_WithReferral(t *testing.T) {
	svc := newService(newRepo())
	olena, err := svc.Create(ctx, orgA, domain.Draft{FullName: "Олена Коваль", Phone: "+380 (67) 123-45-67"})
	if err != nil {
		t.Fatal(err)
	}
	if olena.Phone != "+380671234567" {
		t.Fatalf("phone = %q", olena.Phone)
	}
	irina, err := svc.Create(ctx, orgA, domain.Draft{FullName: "Ірина Бойко", ReferredBy: &olena.ID})
	if err != nil {
		t.Fatal(err)
	}
	if *irina.ReferredBy != olena.ID {
		t.Fatalf("referredBy = %v", irina.ReferredBy)
	}
}

func TestCreate_ReferralMustBeInTheSameOrganization(t *testing.T) {
	svc := newService(newRepo())
	stranger, _ := svc.Create(ctx, orgB, domain.Draft{FullName: "Чужа людина"})

	_, err := svc.Create(ctx, orgA, domain.Draft{FullName: "Ірина", ReferredBy: &stranger.ID})
	if code := fieldCode(t, err, "referredById"); code != "not_found" {
		t.Fatalf("code = %s", code)
	}
	missing := domain.ID("nope")
	_, err = svc.Create(ctx, orgA, domain.Draft{FullName: "Ірина", ReferredBy: &missing})
	if code := fieldCode(t, err, "referredById"); code != "not_found" {
		t.Fatalf("code = %s", code)
	}
}

func TestCreate_ArchivedReferrerIsAllowed(t *testing.T) {
	svc := newService(newRepo())
	olena, _ := svc.Create(ctx, orgA, domain.Draft{FullName: "Олена"})
	if _, err := svc.Archive(ctx, orgA, olena.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, orgA, domain.Draft{FullName: "Ірина", ReferredBy: &olena.ID}); err != nil {
		t.Fatal(err)
	}
}

func TestUpdate(t *testing.T) {
	svc := newService(newRepo())
	olena, _ := svc.Create(ctx, orgA, domain.Draft{FullName: "Олена", Phone: "+380671234567", Links: []string{"https://t.me/olena"}})

	got, err := svc.Update(ctx, orgA, olena.ID, app.Patch{Phone: ptr("+380 50 000 00 00")})
	if err != nil {
		t.Fatal(err)
	}
	if got.Phone != "+380500000000" || got.FullName != "Олена" || len(got.Links) != 1 {
		t.Fatalf("got %+v", got.Profile)
	}

	got, err = svc.Update(ctx, orgA, olena.ID, app.Patch{Phone: ptr(""), Links: ptr([]string{})})
	if err != nil || got.Phone != "" || len(got.Links) != 0 {
		t.Fatalf("clearing: %+v, %v", got.Profile, err)
	}

	_, err = svc.Update(ctx, orgA, olena.ID, app.Patch{ReferredBy: app.SetRef(&olena.ID)})
	if code := fieldCode(t, err, "referredById"); code != "self" {
		t.Fatalf("self referral: %s", code)
	}

	irina, _ := svc.Create(ctx, orgA, domain.Draft{FullName: "Ірина"})
	got, _ = svc.Update(ctx, orgA, olena.ID, app.Patch{ReferredBy: app.SetRef(&irina.ID)})
	if got.ReferredBy == nil || *got.ReferredBy != irina.ID {
		t.Fatalf("referral not set: %+v", got.ReferredBy)
	}
	got, _ = svc.Update(ctx, orgA, olena.ID, app.Patch{ReferredBy: app.SetRef(nil)})
	if got.ReferredBy != nil {
		t.Fatalf("referral not cleared")
	}

	if _, err := svc.Update(ctx, orgB, olena.ID, app.Patch{FullName: ptr("x")}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("other org update: %v", err)
	}
}

func TestArchiveAndRestore(t *testing.T) {
	svc := newService(newRepo())
	p, _ := svc.Create(ctx, orgA, domain.Draft{FullName: "Олена"})

	archived, err := svc.Archive(ctx, orgA, p.ID)
	if err != nil || !archived.Archived() {
		t.Fatalf("archive: %+v, %v", archived, err)
	}
	restored, err := svc.Restore(ctx, orgA, p.ID)
	if err != nil || restored.Archived() {
		t.Fatalf("restore: %+v, %v", restored, err)
	}
	if _, err := svc.Archive(ctx, orgB, p.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("other org archive: %v", err)
	}
}

func TestGet_CardWithReferralsAndNoActivity(t *testing.T) {
	svc := newService(newRepo())
	olena, _ := svc.Create(ctx, orgA, domain.Draft{FullName: "Олена Коваль"})
	irina, _ := svc.Create(ctx, orgA, domain.Draft{FullName: "Ірина Бойко", ReferredBy: &olena.ID})
	marta, _ := svc.Create(ctx, orgA, domain.Draft{FullName: "Марта Лис", ReferredBy: &olena.ID})
	_, _ = svc.Archive(ctx, orgA, marta.ID)

	card, err := svc.Get(ctx, orgA, irina.ID)
	if err != nil {
		t.Fatal(err)
	}
	if card.ReferredBy == nil || card.ReferredBy.FullName != "Олена Коваль" {
		t.Fatalf("referredBy = %+v", card.ReferredBy)
	}
	if card.Visits.TotalServices != 0 || card.Visits.TotalVisits != 0 || card.Visits.LastService != nil ||
		card.Visits.LastVisit != nil || card.Sales.TotalSales != 0 || card.Sales.LastSale != nil {
		t.Fatalf("activity = %+v %+v", card.Visits, card.Sales)
	}

	card, _ = svc.Get(ctx, orgA, olena.ID)
	if got := fmt.Sprint(card.Referrals); got != fmt.Sprintf("[{%s Ірина Бойко false} {%s Марта Лис true}]", irina.ID, marta.ID) {
		t.Fatalf("referrals = %s", got)
	}

	if _, err := svc.Get(ctx, orgB, olena.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("other org: %v", err)
	}
}

func TestGet_ActivityFromSources(t *testing.T) {
	repo := newRepo()
	p, _ := newService(repo).Create(ctx, orgA, domain.Draft{FullName: "Олена"})
	at := time.Date(2026, 3, 20, 10, 0, 0, 0, time.UTC)
	svc := app.NewService(repo, phone,
		visits{p.ID: {LastService: &app.Event{ID: "v1", Name: "Стрижка", At: at}, LastVisit: &at, TotalServices: 3, TotalVisits: 2}},
		sales{p.ID: {LastSale: &app.Event{ID: "s1", At: at}, TotalSales: 1}})

	card, err := svc.Get(ctx, orgA, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if card.Visits.TotalServices != 3 || card.Visits.TotalVisits != 2 || card.Visits.LastService.Name != "Стрижка" ||
		card.Sales.TotalSales != 1 || card.Sales.LastSale.ID != "s1" {
		t.Fatalf("activity = %+v %+v", card.Visits, card.Sales)
	}
}

func TestList(t *testing.T) {
	svc := newService(newRepo())
	for i := range 7 {
		_, _ = svc.Create(ctx, orgA, domain.Draft{FullName: fmt.Sprintf("Людина %02d", i)})
	}
	archived, _ := svc.Create(ctx, orgA, domain.Draft{FullName: "Архівна"})
	_, _ = svc.Archive(ctx, orgA, archived.ID)
	_, _ = svc.Create(ctx, orgB, domain.Draft{FullName: "Людина з B"})

	var names []string
	var cursor *app.Cursor
	for range 10 {
		page, err := svc.List(ctx, orgA, app.ListQuery{After: cursor, Limit: 3})
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range page.Items {
			names = append(names, p.FullName)
		}
		if page.Next == nil {
			break
		}
		cursor = page.Next
	}
	if fmt.Sprint(names) != "[Людина 00 Людина 01 Людина 02 Людина 03 Людина 04 Людина 05 Людина 06]" {
		t.Fatalf("names = %v", names)
	}

	page, _ := svc.List(ctx, orgA, app.ListQuery{Archived: true})
	if len(page.Items) != 1 || page.Items[0].FullName != "Архівна" {
		t.Fatalf("archived = %+v", page.Items)
	}
}

func TestList_LimitIsBounded(t *testing.T) {
	if q := app.NormalizeListQuery(app.ListQuery{}); q.Limit != 50 {
		t.Fatalf("default limit = %d", q.Limit)
	}
	if q := app.NormalizeListQuery(app.ListQuery{Limit: 1000}); q.Limit != 100 {
		t.Fatalf("max limit = %d", q.Limit)
	}
}

func TestExistsAndNames(t *testing.T) {
	svc := newService(newRepo())
	olena, _ := svc.Create(ctx, orgA, domain.Draft{FullName: "Олена"})
	marta, _ := svc.Create(ctx, orgA, domain.Draft{FullName: "Марта"})
	_, _ = svc.Archive(ctx, orgA, marta.ID)

	if active, err := svc.Exists(ctx, orgA, olena.ID); err != nil || !active {
		t.Fatalf("olena: %v %v", active, err)
	}
	if active, err := svc.Exists(ctx, orgA, marta.ID); err != nil || active {
		t.Fatalf("archived marta: %v %v", active, err)
	}
	if _, err := svc.Exists(ctx, orgB, olena.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("other org: %v", err)
	}
	refs, _ := svc.Refs(ctx, orgA, []domain.ID{olena.ID, marta.ID, "nope"})
	if len(refs) != 2 || refs[olena.ID].FullName != "Олена" || !refs[marta.ID].Archived {
		t.Fatalf("refs = %+v", refs)
	}
}

// add-calendar: the list shows each person's last visit date.
func TestList_LastVisit(t *testing.T) {
	repo := newRepo()
	plain := newService(repo)
	olena, _ := plain.Create(ctx, orgA, domain.Draft{FullName: "Олена"})
	_, _ = plain.Create(ctx, orgA, domain.Draft{FullName: "Ірина"})
	at := time.Date(2026, 5, 12, 10, 0, 0, 0, time.UTC)
	svc := app.NewService(repo, phone, visits{olena.ID: {LastVisit: &at, TotalVisits: 1}}, app.NoSales{})

	page, err := svc.List(ctx, orgA, app.ListQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.LastVisit) != 1 || !page.LastVisit[olena.ID].Equal(at) {
		t.Fatalf("last visits = %v", page.LastVisit)
	}
}
