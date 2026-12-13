package calendar_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/calendar"
	"github.com/bostud/zapys/apps/api/internal/modules/organization"
	platformpg "github.com/bostud/zapys/apps/api/internal/platform/postgres"
	"github.com/bostud/zapys/apps/api/internal/testinfra"
	"github.com/bostud/zapys/apps/api/migrations"
)

type people map[string]string

func (p people) Bookable(_ context.Context, _, id string) (bool, error) {
	_, ok := p[id]
	return ok, nil
}
func (p people) Names(_ context.Context, _ string, ids []string) (map[string]string, error) {
	out := map[string]string{}
	for _, id := range ids {
		if n, ok := p[id]; ok {
			out[id] = n
		}
	}
	return out, nil
}

type services map[string]string

func (s services) ForBooking(_ context.Context, _, id string) (calendar.Booking, bool, error) {
	_, ok := s[id]
	return calendar.Booking{Price: 60000, Duration: 60}, ok, nil
}
func (s services) Names(_ context.Context, _ string, ids []string) (map[string]string, error) {
	return people(s).Names(context.Background(), "", ids)
}

func TestFacade_VisitStatsAndServiceUsage(t *testing.T) {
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
	kyiv, _ := time.LoadLocation("Europe/Kyiv")
	now := time.Date(2026, 5, 13, 12, 0, 0, 0, kyiv)
	olena, man, ped := testinfra.NewUUID(), testinfra.NewUUID(), testinfra.NewUUID()
	m := calendar.New(calendar.Deps{
		Postgres: pool, Log: log, Now: func() time.Time { return now },
		People: people{olena: "Олена"}, Services: services{man: "Манікюр", ped: "Педикюр"},
	})
	a, _ := testinfra.TwoOrganizations(t)
	mux := http.NewServeMux()
	m.RegisterHTTP(mux)
	book := func(service, at string) {
		body := `{"personId":"` + olena + `","serviceId":"` + service + `","startsAt":"` + at + `"}`
		req := httptest.NewRequest(http.MethodPost, "/api/calendar/records", strings.NewReader(body))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req.WithContext(organization.WithOrg(ctx, a)))
		if rec.Code != http.StatusCreated {
			t.Fatalf("book = %d %s", rec.Code, rec.Body)
		}
		var v struct{ ServiceName string }
		_ = json.Unmarshal(rec.Body.Bytes(), &v)
		if v.ServiceName == "" {
			t.Fatalf("no service name in %s", rec.Body)
		}
	}
	book(man, "2026-05-10T10:00:00+03:00")
	book(ped, "2026-05-10T12:00:00+03:00")
	book(man, "2026-05-12T10:00:00+03:00")
	book(man, "2026-05-20T10:00:00+03:00") // future

	stats, err := m.VisitStats(ctx, a.ID, kyiv, []string{olena})
	if err != nil {
		t.Fatal(err)
	}
	if s := stats[olena]; s.Services != 3 || s.Visits != 2 || s.LastServiceID != man || !s.LastVisit.Equal(time.Date(2026, 5, 12, 10, 0, 0, 0, kyiv)) {
		t.Fatalf("stats = %+v", s)
	}
	usage, err := m.ServiceUsage(ctx, a.ID, []string{man, ped}, time.Date(2026, 5, 11, 0, 0, 0, 0, kyiv), time.Date(2026, 5, 18, 0, 0, 0, 0, kyiv))
	if err != nil {
		t.Fatal(err)
	}
	if usage[man].Count != 1 || usage[ped].Count != 0 || usage[ped].LastUsedAt == nil {
		t.Fatalf("usage = %+v", usage)
	}
}
