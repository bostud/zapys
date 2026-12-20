package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/calendar/app"
	"github.com/bostud/zapys/apps/api/internal/modules/calendar/app/apptest"
	"github.com/bostud/zapys/apps/api/internal/modules/calendar/domain"
)

var ctx = context.Background()

const (
	orgA = domain.OrgID("org-a")
	orgB = domain.OrgID("org-b")
)

var (
	kyiv, _ = time.LoadLocation("Europe/Kyiv")
	// now is Wednesday 2026-05-13 12:00 in Kyiv.
	now = time.Date(2026, 5, 13, 12, 0, 0, 0, kyiv)
	at  = time.Date(2026, 5, 14, 10, 0, 0, 0, kyiv)
)

type world struct {
	svc      *app.Service
	repo     *apptest.MemRepo
	people   apptest.People
	services apptest.Services
}

func newWorld(t *testing.T) *world {
	t.Helper()
	people := apptest.People{
		"olena":  {Org: orgA, Name: "Олена Коваль"},
		"marta":  {Org: orgA, Name: "Марта Лис", Archived: true},
		"theirs": {Org: orgB, Name: "Чужа"},
	}
	services := apptest.Services{
		"man": {Org: orgA, Name: "Манікюр", Active: true, Booking: app.Booking{Price: 60000, Duration: 90}},
		"ped": {Org: orgA, Name: "Педикюр", Active: true, Booking: app.Booking{Price: 70000, Duration: 60}},
		"old": {Org: orgA, Name: "Стара послуга", Active: false, Booking: app.Booking{Price: 1, Duration: 5}},
	}
	repo := apptest.NewMemRepo()
	return &world{
		svc:  app.NewService(repo, people, services, func() time.Time { return now }),
		repo: repo, people: people, services: services,
	}
}

func fieldsOf(t *testing.T, err error) map[string]string {
	t.Helper()
	var ve *domain.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("err = %v, want ValidationError", err)
	}
	out := map[string]string{}
	for _, f := range ve.Fields {
		out[f.Field] = f.Code
	}
	return out
}

func (w *world) create(t *testing.T, in app.NewRecord) app.View {
	t.Helper()
	v, err := w.svc.Create(ctx, orgA, in)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func ptr[T any](v T) *T { return &v }

// --- CreateRecord ---------------------------------------------------------

func TestCreate_DefaultsFromService(t *testing.T) {
	w := newWorld(t)
	v := w.create(t, app.NewRecord{PersonID: "olena", ServiceID: "man", StartsAt: at})
	if v.Status != domain.Scheduled || v.Price != 60000 || v.Duration != 90 || !v.StartsAt.Equal(at) {
		t.Fatalf("record = %+v", v.Record)
	}
	if v.PersonName != "Олена Коваль" || v.ServiceName != "Манікюр" {
		t.Fatalf("names = %q %q", v.PersonName, v.ServiceName)
	}
}

func TestCreate_OwnPriceAndDuration(t *testing.T) {
	w := newWorld(t)
	v := w.create(t, app.NewRecord{PersonID: "olena", ServiceID: "man", StartsAt: at, Price: ptr(int64(50000)), Duration: ptr(60), Note: "знижка"})
	if v.Price != 50000 || v.Duration != 60 || v.Note != "знижка" {
		t.Fatalf("record = %+v", v.Record)
	}
}

func TestCreate_PriceStaysWhenServiceChanges(t *testing.T) {
	w := newWorld(t)
	v := w.create(t, app.NewRecord{PersonID: "olena", ServiceID: "man", StartsAt: at})
	man := w.services["man"]
	man.Price = 65000
	w.services["man"] = man
	got, err := w.repo.Get(ctx, orgA, v.ID)
	if err != nil || got.Price != 60000 {
		t.Fatalf("stored price = %d %v", got.Price, err)
	}
}

func TestCreate_InactiveOrForeign(t *testing.T) {
	w := newWorld(t)
	cases := []struct {
		name   string
		in     app.NewRecord
		fields map[string]string
	}{
		{"archived person", app.NewRecord{PersonID: "marta", ServiceID: "man", StartsAt: at}, map[string]string{"personId": "not_found"}},
		{"other org's person", app.NewRecord{PersonID: "theirs", ServiceID: "man", StartsAt: at}, map[string]string{"personId": "not_found"}},
		{"inactive service", app.NewRecord{PersonID: "olena", ServiceID: "old", StartsAt: at}, map[string]string{"serviceId": "not_found"}},
		{"both missing", app.NewRecord{StartsAt: at}, map[string]string{"personId": "required", "serviceId": "required"}},
		{"bad own duration", app.NewRecord{PersonID: "olena", ServiceID: "man", StartsAt: at, Duration: ptr(7)}, map[string]string{"durationMinutes": "invalid"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := w.svc.Create(ctx, orgA, tc.in)
			got := fieldsOf(t, err)
			for f, code := range tc.fields {
				if got[f] != code {
					t.Errorf("%s = %q, want %q (%v)", f, got[f], code, got)
				}
			}
		})
	}
	if len(w.repo.Records) != 0 {
		t.Fatalf("stored %d records", len(w.repo.Records))
	}
}

// --- UpdateRecord, Cancel, Restore, Delete --------------------------------

func TestUpdate_MoveTime(t *testing.T) {
	w := newWorld(t)
	v := w.create(t, app.NewRecord{PersonID: "olena", ServiceID: "man", StartsAt: at})
	noon := at.Add(2 * time.Hour)
	got, err := w.svc.Update(ctx, orgA, v.ID, app.Patch{StartsAt: &noon})
	if err != nil || !got.StartsAt.Equal(noon) || got.Price != 60000 {
		t.Fatalf("update = %+v %v", got.Record, err)
	}
}

func TestUpdate_InactiveServiceUnchangedIsAllowed(t *testing.T) {
	w := newWorld(t)
	v := w.create(t, app.NewRecord{PersonID: "olena", ServiceID: "man", StartsAt: at})
	man := w.services["man"]
	man.Active = false
	w.services["man"] = man
	marta := w.people["olena"]
	marta.Archived = true
	w.people["olena"] = marta

	note := "перенесено"
	if _, err := w.svc.Update(ctx, orgA, v.ID, app.Patch{Note: &note, ServiceID: ptr(domain.ServiceID("man"))}); err != nil {
		t.Fatalf("edit with unchanged inactive service and archived person: %v", err)
	}
}

func TestUpdate_ChangeToInactiveIsRejected(t *testing.T) {
	w := newWorld(t)
	v := w.create(t, app.NewRecord{PersonID: "olena", ServiceID: "man", StartsAt: at})
	if _, err := w.svc.Update(ctx, orgA, v.ID, app.Patch{ServiceID: ptr(domain.ServiceID("old"))}); fieldsOf(t, err)["serviceId"] != "not_found" {
		t.Fatalf("to inactive service = %v", err)
	}
	if _, err := w.svc.Update(ctx, orgA, v.ID, app.Patch{PersonID: ptr(domain.PersonID("marta"))}); fieldsOf(t, err)["personId"] != "not_found" {
		t.Fatalf("to archived person = %v", err)
	}
}

func TestUpdate_ChangedServiceBringsItsDefaults(t *testing.T) {
	w := newWorld(t)
	v := w.create(t, app.NewRecord{PersonID: "olena", ServiceID: "man", StartsAt: at})
	got, err := w.svc.Update(ctx, orgA, v.ID, app.Patch{ServiceID: ptr(domain.ServiceID("ped"))})
	if err != nil || got.Price != 70000 || got.Duration != 60 || got.ServiceName != "Педикюр" {
		t.Fatalf("update = %+v %v", got, err)
	}
	own, err := w.svc.Update(ctx, orgA, v.ID, app.Patch{ServiceID: ptr(domain.ServiceID("man")), Price: ptr(int64(1000))})
	if err != nil || own.Price != 1000 || own.Duration != 90 {
		t.Fatalf("update with own price = %+v %v", own.Record, err)
	}
}

func TestCancelRestoreDelete(t *testing.T) {
	w := newWorld(t)
	v := w.create(t, app.NewRecord{PersonID: "olena", ServiceID: "man", StartsAt: at})
	c, err := w.svc.Cancel(ctx, orgA, v.ID)
	if err != nil || c.Status != domain.Cancelled || c.PersonName != "Олена Коваль" {
		t.Fatalf("cancel = %+v %v", c, err)
	}
	if _, err := w.svc.Cancel(ctx, orgA, v.ID); !errors.Is(err, domain.ErrStatus) {
		t.Fatalf("cancel twice = %v", err)
	}
	r, err := w.svc.Restore(ctx, orgA, v.ID)
	if err != nil || r.Status != domain.Scheduled {
		t.Fatalf("restore = %+v %v", r, err)
	}
	if err := w.svc.Delete(ctx, orgB, v.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("delete from other org = %v", err)
	}
	if err := w.svc.Delete(ctx, orgA, v.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.Cancel(ctx, orgA, v.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("cancel deleted = %v", err)
	}
}

// --- ListRange ------------------------------------------------------------

func TestListRange(t *testing.T) {
	w := newWorld(t)
	w.create(t, app.NewRecord{PersonID: "olena", ServiceID: "ped", StartsAt: at.Add(time.Hour)})
	w.create(t, app.NewRecord{PersonID: "olena", ServiceID: "man", StartsAt: at})
	w.create(t, app.NewRecord{PersonID: "olena", ServiceID: "man", StartsAt: at.AddDate(0, 0, 50)})
	from := time.Date(2026, 4, 27, 0, 0, 0, 0, kyiv)
	got, err := w.svc.ListRange(ctx, orgA, domain.Range{From: from, To: from.AddDate(0, 0, 42)})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ServiceName != "Манікюр" || got[1].ServiceName != "Педикюр" || got[0].PersonName != "Олена Коваль" {
		t.Fatalf("list = %+v", got)
	}
}

func TestListRange_Limits(t *testing.T) {
	w := newWorld(t)
	from := time.Date(2026, 3, 23, 0, 0, 0, 0, kyiv)
	// 42 days across the DST change are 42×24 − 1 hours: still fine.
	if _, err := w.svc.ListRange(ctx, orgA, domain.Range{From: from, To: from.AddDate(0, 0, 42)}); err != nil {
		t.Fatalf("42 days: %v", err)
	}
	_, err := w.svc.ListRange(ctx, orgA, domain.Range{From: from, To: from.AddDate(0, 0, 90)})
	if fieldsOf(t, err)["to"] != "too_long" {
		t.Fatalf("90 days = %v", err)
	}
	_, err = w.svc.ListRange(ctx, orgA, domain.Range{From: from, To: from})
	if fieldsOf(t, err)["to"] != "invalid" {
		t.Fatalf("empty range = %v", err)
	}
}

// --- Compare --------------------------------------------------------------

func week(y int, m time.Month, d int) domain.Range {
	from := time.Date(y, m, d, 0, 0, 0, 0, kyiv)
	return domain.Range{From: from, To: from.AddDate(0, 0, 7)}
}

func TestCompare(t *testing.T) {
	w := newWorld(t)
	w.repo.Aggregates = app.Aggregates{
		A: app.PeriodAggregate{
			Metrics:   domain.Metrics{Records: 12, People: 9, Revenue: 1200000, Cancelled: 1},
			ByService: map[domain.ServiceID]app.Totals{"man": {Records: 12, Revenue: 1200000}, "gone": {}},
		},
		B: app.PeriodAggregate{
			Metrics:   domain.Metrics{Records: 10, People: 8, Revenue: 1000000},
			ByService: map[domain.ServiceID]app.Totals{"man": {Records: 8, Revenue: 800000}, "old": {Records: 2, Revenue: 200000}},
		},
	}
	a, b := week(2026, 5, 11), week(2026, 5, 4)

	c, err := w.svc.Compare(ctx, orgA, a, b, false)
	if err != nil {
		t.Fatal(err)
	}
	if w.repo.AskedA != a || w.repo.AskedB != b || c.Trimmed {
		t.Fatalf("whole periods asked %v %v trimmed=%v", w.repo.AskedA, w.repo.AskedB, c.Trimmed)
	}
	if c.Diff.Revenue.Abs != 200000 || *c.Diff.Revenue.Percent != 20 || c.Diff.Cancelled.Percent != nil {
		t.Fatalf("diff = %+v", c.Diff)
	}
	if len(c.Services) != 2 {
		t.Fatalf("services = %+v", c.Services)
	}
	man, old := c.Services[0], c.Services[1]
	if man.Name != "Манікюр" || man.A.Records != 12 || man.B.Records != 8 || man.Records.Abs != 4 {
		t.Fatalf("Манікюр = %+v", man)
	}
	// Only in B, inactive: still listed with 0 for A.
	if old.Name != "Стара послуга" || old.A.Records != 0 || old.B.Revenue != 200000 || old.Revenue.Percent == nil {
		t.Fatalf("Стара послуга = %+v", old)
	}
}

func TestCompare_SameElapsed(t *testing.T) {
	w := newWorld(t)
	a, b := week(2026, 5, 11), week(2026, 5, 4)
	c, err := w.svc.Compare(ctx, orgA, a, b, true)
	if err != nil {
		t.Fatal(err)
	}
	if !c.Trimmed || !w.repo.AskedA.To.Equal(now) || !w.repo.AskedB.To.Equal(time.Date(2026, 5, 6, 12, 0, 0, 0, kyiv)) {
		t.Fatalf("asked A to %v, B to %v, trimmed=%v", w.repo.AskedA.To, w.repo.AskedB.To, c.Trimmed)
	}
	// A in the past: whole periods even with sameElapsed.
	past, _ := w.svc.Compare(ctx, orgA, week(2026, 5, 4), week(2026, 4, 27), true)
	if past.Trimmed || !w.repo.AskedA.To.Equal(week(2026, 5, 4).To) {
		t.Fatalf("past A trimmed=%v to %v", past.Trimmed, w.repo.AskedA.To)
	}
}

// --- sources for people and services ---------------------------------------

func TestVisitStatsAndUsageUseTheClock(t *testing.T) {
	w := newWorld(t)
	last := at.Add(-48 * time.Hour)
	w.repo.Stats = map[domain.PersonID]app.VisitStats{"olena": {Services: 3, Visits: 2, LastVisit: last, LastService: "man"}}
	w.repo.Usage = map[domain.ServiceID]app.Usage{"man": {Count: 5, LastUsedAt: &last}}
	stats, err := w.svc.VisitStats(ctx, orgA, []domain.PersonID{"olena"}, kyiv)
	if err != nil || stats["olena"].Visits != 2 {
		t.Fatalf("visit stats = %v %v", stats, err)
	}
	usage, err := w.svc.ServiceUsage(ctx, orgA, []domain.ServiceID{"man"}, week(2026, 5, 11))
	if err != nil || usage["man"].Count != 5 {
		t.Fatalf("usage = %v %v", usage, err)
	}
}

// The summary is counted at the service's clock for the asked range.
func TestService_Summary(t *testing.T) {
	w := newWorld(t)
	week := domain.Range{From: time.Date(2026, 5, 11, 0, 0, 0, 0, kyiv), To: time.Date(2026, 5, 18, 0, 0, 0, 0, kyiv)}
	w.repo.Sum = domain.Summary{Records: domain.Split{Finished: 2, Upcoming: 2}, People: domain.PeopleSplit{Finished: 2, Planned: 3}}

	got, err := w.svc.Summary(ctx, orgA, week)
	if err != nil {
		t.Fatal(err)
	}
	if got != w.repo.Sum {
		t.Fatalf("summary = %+v", got)
	}
	if w.repo.SumRange != week || !w.repo.SumNow.Equal(now) {
		t.Fatalf("asked range %+v at %v, want %+v at %v", w.repo.SumRange, w.repo.SumNow, week, now)
	}
}
