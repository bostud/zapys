package postgres_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bostud/zapys/apps/api/internal/modules/calendar/adapters/postgres"
	"github.com/bostud/zapys/apps/api/internal/modules/calendar/app"
	"github.com/bostud/zapys/apps/api/internal/modules/calendar/domain"
	platformpg "github.com/bostud/zapys/apps/api/internal/platform/postgres"
	"github.com/bostud/zapys/apps/api/internal/testinfra"
	"github.com/bostud/zapys/apps/api/migrations"
)

var (
	ctx     = context.Background()
	kyiv, _ = time.LoadLocation("Europe/Kyiv")
)

func kt(y int, m time.Month, d, h, min int) time.Time { return time.Date(y, m, d, h, min, 0, 0, kyiv) }

type fixture struct {
	repo          *postgres.Records
	pool          *pgxpool.Pool
	a, b          domain.OrgID
	olena, iryna  domain.PersonID
	man, ped, cut domain.ServiceID
}

func setup(t *testing.T) fixture {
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
	id := func() string { return testinfra.NewUUID() }
	return fixture{
		repo: postgres.NewRecords(pool), pool: pool, a: domain.OrgID(a.ID), b: domain.OrgID(b.ID),
		olena: domain.PersonID(id()), iryna: domain.PersonID(id()),
		man: domain.ServiceID(id()), ped: domain.ServiceID(id()), cut: domain.ServiceID(id()),
	}
}

func (f fixture) add(t *testing.T, org domain.OrgID, p domain.PersonID, s domain.ServiceID, at time.Time, price int64) domain.Record {
	t.Helper()
	r, err := f.repo.Insert(ctx, org, domain.Details{PersonID: p, ServiceID: s, StartsAt: at, Duration: 60, Price: price})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func (f fixture) cancel(t *testing.T, r domain.Record) {
	t.Helper()
	r.Status = domain.Cancelled
	if _, err := f.repo.Save(ctx, r); err != nil {
		t.Fatal(err)
	}
}

func TestRecords_CRUD(t *testing.T) {
	f := setup(t)
	at := kt(2026, 5, 14, 10, 0)
	r, err := f.repo.Insert(ctx, f.a, domain.Details{PersonID: f.olena, ServiceID: f.man, StartsAt: at, Duration: 90, Price: 60000, Note: "тонкі"})
	if err != nil {
		t.Fatal(err)
	}
	if r.ID == "" || r.Status != domain.Scheduled || !r.StartsAt.Equal(at) || r.Duration != 90 || r.Price != 60000 || r.Note != "тонкі" || r.PersonID != f.olena {
		t.Fatalf("inserted = %+v", r)
	}
	got, err := f.repo.Get(ctx, f.a, r.ID)
	if err != nil || got.ServiceID != f.man {
		t.Fatalf("get = %+v %v", got, err)
	}
	got.StartsAt, got.Status, got.ServiceID, got.Price = at.Add(2*time.Hour), domain.Cancelled, f.ped, 1
	saved, err := f.repo.Save(ctx, got)
	if err != nil || !saved.StartsAt.Equal(at.Add(2*time.Hour)) || saved.Status != domain.Cancelled || saved.ServiceID != f.ped || saved.Price != 1 {
		t.Fatalf("save = %+v %v", saved, err)
	}
	if err := f.repo.Delete(ctx, f.a, r.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.repo.Get(ctx, f.a, r.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("get deleted = %v", err)
	}
	if err := f.repo.Delete(ctx, f.a, r.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("delete twice = %v", err)
	}
	if _, err := f.repo.Get(ctx, f.a, "not-a-uuid"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("bad id = %v", err)
	}
}

func TestRecords_InRangeIsHalfOpen(t *testing.T) {
	f := setup(t)
	from, to := kt(2026, 5, 11, 0, 0), kt(2026, 5, 18, 0, 0)
	f.add(t, f.a, f.olena, f.man, from.Add(-time.Minute), 1)
	first := f.add(t, f.a, f.olena, f.man, from, 1)
	f.add(t, f.a, f.olena, f.ped, to.Add(-time.Minute), 1)
	f.add(t, f.a, f.olena, f.man, to, 1)
	f.add(t, f.a, f.iryna, f.ped, from.Add(time.Hour), 1)
	got, err := f.repo.InRange(ctx, f.a, domain.Range{From: from, To: to})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].ID != first.ID || got[2].ServiceID != f.ped {
		t.Fatalf("in range = %d %+v", len(got), got)
	}
}

func TestRecords_VisitStats(t *testing.T) {
	f := setup(t)
	now := kt(2026, 5, 13, 12, 0)
	// Two services on 10 May, one on 12 May; cancelled and future ones do not count.
	f.add(t, f.a, f.olena, f.man, kt(2026, 5, 10, 10, 0), 1)
	f.add(t, f.a, f.olena, f.ped, kt(2026, 5, 10, 12, 0), 1)
	f.add(t, f.a, f.olena, f.man, kt(2026, 5, 12, 9, 0), 1)
	f.cancel(t, f.add(t, f.a, f.olena, f.cut, kt(2026, 5, 12, 18, 0), 1))
	f.add(t, f.a, f.olena, f.cut, kt(2026, 5, 14, 9, 0), 1)
	f.cancel(t, f.add(t, f.a, f.iryna, f.man, kt(2026, 5, 1, 9, 0), 1))
	f.add(t, f.a, f.iryna, f.man, kt(2026, 5, 20, 9, 0), 1)

	stats, err := f.repo.VisitStats(ctx, f.a, []domain.PersonID{f.olena, f.iryna}, now, kyiv)
	if err != nil {
		t.Fatal(err)
	}
	o := stats[f.olena]
	if o.Services != 3 || o.Visits != 2 || !o.LastVisit.Equal(kt(2026, 5, 12, 9, 0)) || o.LastService != f.man {
		t.Fatalf("olena = %+v", o)
	}
	if _, ok := stats[f.iryna]; ok {
		t.Fatalf("iryna has only cancelled and future records: %+v", stats[f.iryna])
	}
}

func TestRecords_ServiceUsage(t *testing.T) {
	f := setup(t)
	now := kt(2026, 5, 31, 23, 0)
	may := domain.Range{From: kt(2026, 5, 1, 0, 0), To: kt(2026, 6, 1, 0, 0)}
	for d := 1; d <= 5; d++ {
		f.add(t, f.a, f.olena, f.man, kt(2026, 5, d, 10, 0), 1)
	}
	f.cancel(t, f.add(t, f.a, f.olena, f.man, kt(2026, 5, 6, 10, 0), 1))
	f.add(t, f.a, f.olena, f.ped, kt(2026, 4, 20, 10, 0), 1)

	usage, err := f.repo.ServiceUsage(ctx, f.a, []domain.ServiceID{f.man, f.ped, f.cut}, may, now)
	if err != nil {
		t.Fatal(err)
	}
	if u := usage[f.man]; u.Count != 5 || !u.LastUsedAt.Equal(kt(2026, 5, 5, 10, 0)) {
		t.Fatalf("man = %+v", u)
	}
	if u := usage[f.ped]; u.Count != 0 || !u.LastUsedAt.Equal(kt(2026, 4, 20, 10, 0)) {
		t.Fatalf("ped = %+v", u)
	}
	if _, ok := usage[f.cut]; ok {
		t.Fatal("unused service present")
	}
	// A future record is not a visit yet.
	f.add(t, f.a, f.olena, f.cut, kt(2026, 5, 31, 23, 30), 1)
	if usage, _ := f.repo.ServiceUsage(ctx, f.a, []domain.ServiceID{f.cut}, may, now); usage[f.cut].Count != 0 {
		t.Fatalf("future counted: %+v", usage[f.cut])
	}
}

func TestRecords_Aggregate(t *testing.T) {
	f := setup(t)
	a := domain.Range{From: kt(2026, 5, 11, 0, 0), To: kt(2026, 5, 18, 0, 0)}
	b := domain.Range{From: kt(2026, 5, 4, 0, 0), To: kt(2026, 5, 11, 0, 0)}
	f.add(t, f.a, f.olena, f.man, kt(2026, 5, 11, 10, 0), 60000)
	f.add(t, f.a, f.olena, f.ped, kt(2026, 5, 12, 10, 0), 70000)
	f.add(t, f.a, f.iryna, f.man, kt(2026, 5, 17, 23, 0), 60000) // future records count too
	f.cancel(t, f.add(t, f.a, f.iryna, f.cut, kt(2026, 5, 13, 10, 0), 30000))
	f.add(t, f.a, f.olena, f.cut, kt(2026, 5, 5, 10, 0), 30000)

	agg, err := f.repo.Aggregate(ctx, f.a, a, b)
	if err != nil {
		t.Fatal(err)
	}
	if m := agg.A.Metrics; m.Records != 3 || m.People != 2 || m.Revenue != 190000 || m.Cancelled != 1 {
		t.Fatalf("A = %+v", m)
	}
	if m := agg.B.Metrics; m.Records != 1 || m.People != 1 || m.Revenue != 30000 || m.Cancelled != 0 {
		t.Fatalf("B = %+v", m)
	}
	if got := agg.A.ByService[f.man]; got != (app.Totals{Records: 2, Revenue: 120000}) {
		t.Fatalf("A man = %+v", got)
	}
	if got := agg.A.ByService[f.cut]; got != (app.Totals{}) {
		t.Fatalf("A cut (cancelled only) = %+v", got)
	}
	if got := agg.B.ByService[f.cut]; got != (app.Totals{Records: 1, Revenue: 30000}) {
		t.Fatalf("B cut = %+v", got)
	}
}

// 29 March 2026: Kyiv moves to summer time at 03:00. Visits that day are one
// day, and week/month boundaries are local midnights.
func TestRecords_DST(t *testing.T) {
	f := setup(t)
	f.add(t, f.a, f.olena, f.man, kt(2026, 3, 29, 1, 0), 1)   // +02:00
	f.add(t, f.a, f.olena, f.ped, kt(2026, 3, 29, 23, 30), 1) // +03:00
	f.add(t, f.a, f.olena, f.man, kt(2026, 3, 30, 0, 0), 1)   // next week, next day
	now := kt(2026, 4, 2, 12, 0)

	stats, err := f.repo.VisitStats(ctx, f.a, []domain.PersonID{f.olena}, now, kyiv)
	if err != nil {
		t.Fatal(err)
	}
	if s := stats[f.olena]; s.Services != 3 || s.Visits != 2 {
		t.Fatalf("stats = %+v", s)
	}
	week := domain.Range{From: kt(2026, 3, 23, 0, 0), To: kt(2026, 3, 30, 0, 0)}
	in, _ := f.repo.InRange(ctx, f.a, week)
	if len(in) != 2 {
		t.Fatalf("week of 23 March has %d records", len(in))
	}
	march := domain.Range{From: kt(2026, 3, 1, 0, 0), To: kt(2026, 4, 1, 0, 0)}
	usage, _ := f.repo.ServiceUsage(ctx, f.a, []domain.ServiceID{f.man}, march, now)
	if usage[f.man].Count != 2 {
		t.Fatalf("March usage = %+v", usage[f.man])
	}
}

func TestRecords_TwoOrganizations(t *testing.T) {
	f := setup(t)
	theirs := f.add(t, f.b, f.olena, f.man, kt(2026, 5, 12, 10, 0), 60000)
	now := kt(2026, 5, 13, 12, 0)
	week := domain.Range{From: kt(2026, 5, 11, 0, 0), To: kt(2026, 5, 18, 0, 0)}

	if _, err := f.repo.Get(ctx, f.a, theirs.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("get = %v", err)
	}
	moved := theirs
	moved.Org, moved.Price = f.a, 1
	if _, err := f.repo.Save(ctx, moved); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("save = %v", err)
	}
	if err := f.repo.Delete(ctx, f.a, theirs.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("delete = %v", err)
	}
	if in, _ := f.repo.InRange(ctx, f.a, week); len(in) != 0 {
		t.Fatalf("range sees %d", len(in))
	}
	if s, _ := f.repo.VisitStats(ctx, f.a, []domain.PersonID{f.olena}, now, kyiv); len(s) != 0 {
		t.Fatalf("visit stats see B: %+v", s)
	}
	if u, _ := f.repo.ServiceUsage(ctx, f.a, []domain.ServiceID{f.man}, week, now); len(u) != 0 {
		t.Fatalf("usage sees B: %+v", u)
	}
	if agg, _ := f.repo.Aggregate(ctx, f.a, week, week); agg.A.Metrics != (domain.Metrics{}) || len(agg.A.ByService) != 0 {
		t.Fatalf("aggregate sees B: %+v", agg)
	}
}

// calendar-summary spec «Середина тижня»: Wednesday 12:00 of 11–17 May 2026.
func TestRecords_Summary_MidWeek(t *testing.T) {
	f := setup(t)
	week := domain.Range{From: kt(2026, 5, 11, 0, 0), To: kt(2026, 5, 18, 0, 0)}
	now := kt(2026, 5, 13, 12, 0)
	marta, oksana := domain.PersonID(testinfra.NewUUID()), domain.PersonID(testinfra.NewUUID())
	f.add(t, f.a, f.olena, f.man, kt(2026, 5, 11, 10, 0), 60000) // Mon, finished
	f.add(t, f.a, f.iryna, f.ped, kt(2026, 5, 12, 10, 0), 40000) // Tue, finished
	f.cancel(t, f.add(t, f.a, oksana, f.man, kt(2026, 5, 13, 9, 0), 60000))
	f.add(t, f.a, marta, f.cut, kt(2026, 5, 14, 10, 0), 50000)   // Thu, upcoming
	f.add(t, f.a, f.olena, f.man, kt(2026, 5, 15, 10, 0), 60000) // Fri, upcoming
	// Outside the week, and another organization's record inside it.
	f.add(t, f.a, oksana, f.man, week.From.Add(-time.Hour), 99900)
	f.add(t, f.a, oksana, f.man, week.To, 99900)
	f.add(t, f.b, oksana, f.man, kt(2026, 5, 12, 10, 0), 99900)

	got, err := f.repo.Summary(ctx, f.a, week, now)
	if err != nil {
		t.Fatal(err)
	}
	want := domain.Summary{
		Records: domain.Split{Finished: 2, Upcoming: 2},
		Revenue: domain.Split{Finished: 100000, Upcoming: 110000},
		People:  domain.PeopleSplit{Finished: 2, Planned: 3},
	}
	if got != want {
		t.Fatalf("summary = %+v, want %+v", got, want)
	}
}

// A record that ended exactly now is finished; one in progress is upcoming;
// an empty period is all zeros.
func TestRecords_Summary_Boundaries(t *testing.T) {
	f := setup(t)
	week := domain.Range{From: kt(2026, 5, 11, 0, 0), To: kt(2026, 5, 18, 0, 0)}
	now := kt(2026, 5, 13, 12, 0)
	f.add(t, f.a, f.olena, f.man, kt(2026, 5, 13, 11, 0), 10000)  // ends at 12:00
	f.add(t, f.a, f.iryna, f.ped, kt(2026, 5, 13, 11, 30), 20000) // in progress

	got, err := f.repo.Summary(ctx, f.a, week, now)
	if err != nil {
		t.Fatal(err)
	}
	want := domain.Summary{
		Records: domain.Split{Finished: 1, Upcoming: 1},
		Revenue: domain.Split{Finished: 10000, Upcoming: 20000},
		People:  domain.PeopleSplit{Finished: 1, Planned: 2},
	}
	if got != want {
		t.Fatalf("summary = %+v, want %+v", got, want)
	}

	empty, err := f.repo.Summary(ctx, f.a, domain.Range{From: week.To, To: week.To.AddDate(0, 0, 7)}, now)
	if err != nil || empty != (domain.Summary{}) {
		t.Fatalf("empty week = %+v %v", empty, err)
	}
}

// finance: visits as income — started, not cancelled, not free.
func TestIncome(t *testing.T) {
	f := setup(t)
	now := kt(2026, 5, 14, 12, 0)
	// 22:30 UTC on the 13th is 01:30 on the 14th in Kyiv.
	night := f.add(t, f.a, f.olena, f.man, time.Date(2026, 5, 13, 22, 30, 0, 0, time.UTC), 10000)
	morning := f.add(t, f.a, f.iryna, f.ped, kt(2026, 5, 14, 10, 0), 50000)
	same := f.add(t, f.a, f.olena, f.ped, kt(2026, 5, 14, 10, 0), 70000)
	before := f.add(t, f.a, f.olena, f.man, kt(2026, 5, 13, 10, 0), 30000)
	f.add(t, f.a, f.olena, f.man, kt(2026, 5, 14, 11, 0), 0)              // free
	f.add(t, f.a, f.olena, f.man, kt(2026, 5, 14, 15, 0), 99999)          // upcoming
	f.cancel(t, f.add(t, f.a, f.olena, f.man, kt(2026, 5, 14, 9, 0), 99)) // cancelled
	f.add(t, f.a, f.olena, f.man, kt(2026, 5, 12, 23, 59), 77)            // before the range
	f.add(t, f.b, f.olena, f.man, kt(2026, 5, 14, 10, 0), 88)             // another organization
	rg := domain.Range{From: kt(2026, 5, 13, 0, 0), To: kt(2026, 5, 15, 0, 0)}

	days, err := f.repo.IncomeByDay(ctx, f.a, rg, now, kyiv)
	if err != nil || len(days) != 2 {
		t.Fatalf("by day = %+v %v", days, err)
	}
	utc := func(d int) time.Time { return time.Date(2026, 5, d, 0, 0, 0, 0, time.UTC) }
	if !days[0].Day.Equal(utc(13)) || days[0].Amount != 30000 || !days[1].Day.Equal(utc(14)) || days[1].Amount != 130000 {
		t.Fatalf("by day = %+v", days)
	}

	first, second := morning.ID, same.ID // same moment: the greater id first
	if first < second {
		first, second = second, first
	}
	want := []domain.ID{first, second, night.ID, before.ID}
	for limit := 1; limit <= 5; limit++ {
		recs, total, err := f.repo.LatestIncome(ctx, f.a, rg, now, limit)
		if err != nil || total != 4 || len(recs) != min(limit, 4) {
			t.Fatalf("limit %d: %d records, total %d, %v", limit, len(recs), total, err)
		}
		for i, r := range recs {
			if r.ID != want[i] {
				t.Errorf("limit %d: record %d = %s, want %s", limit, i, r.ID, want[i])
			}
		}
	}
}

// portal-stats spec: every record of every organization, whatever its status
// and time; deleted ones are gone.
func TestRecords_CountIsPortalWide(t *testing.T) {
	f := setup(t)
	check := func(step string, want int64) {
		t.Helper()
		if n, err := f.repo.Count(ctx); err != nil || n != want {
			t.Fatalf("%s: Count = %d, %v; want %d", step, n, err, want)
		}
	}
	check("empty portal", 0)
	now := time.Now()
	f.add(t, f.a, f.olena, f.man, now.AddDate(0, 0, -7), 1)
	f.add(t, f.a, f.olena, f.man, now.AddDate(0, 0, 7), 1)
	f.cancel(t, f.add(t, f.a, f.olena, f.ped, now, 1))
	gone := f.add(t, f.b, f.iryna, f.cut, now, 1)
	check("past, future, cancelled and another organization's", 4)
	if err := f.repo.Delete(ctx, f.b, gone.ID); err != nil {
		t.Fatal(err)
	}
	check("after a deletion", 3)
}
