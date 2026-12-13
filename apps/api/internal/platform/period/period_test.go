package period_test

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/bostud/zapys/apps/api/internal/platform/period"
)

type bounds struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type fixtureCase struct {
	Name     string  `json:"name"`
	TZ       string  `json:"tz"`
	Kind     string  `json:"kind"`
	Date     string  `json:"date"`
	Instant  string  `json:"instant"`
	From     string  `json:"from"`
	To       string  `json:"to"`
	Hours    float64 `json:"hours"`
	Previous *bounds `json:"previous"`
	Next     *bounds `json:"next"`
}

// The fixture is shared with the web app's Vitest tests (repo root testdata/).
func loadCases(t *testing.T) []fixtureCase {
	t.Helper()
	raw, err := os.ReadFile("../../../../../testdata/periods.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct{ Cases []fixtureCase }
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Cases) == 0 {
		t.Fatal("no cases")
	}
	return f.Cases
}

func checkBounds(t *testing.T, what string, r period.Range, from, to string) {
	t.Helper()
	if got := r.From.Format(time.RFC3339); got != from {
		t.Errorf("%s from = %s, want %s", what, got, from)
	}
	if got := r.To.Format(time.RFC3339); got != to {
		t.Errorf("%s to = %s, want %s", what, got, to)
	}
}

func TestFixture(t *testing.T) {
	for _, c := range loadCases(t) {
		t.Run(c.Name, func(t *testing.T) {
			loc, err := time.LoadLocation(c.TZ)
			if err != nil {
				t.Fatal(err)
			}
			kind, ok := period.ParseKind(c.Kind)
			if !ok {
				t.Fatalf("kind %q", c.Kind)
			}

			var r period.Range
			if c.Date != "" {
				r, err = period.Parse(c.Kind, c.Date, time.Time{}, loc)
				if err != nil {
					t.Fatal(err)
				}
			} else {
				at, err := time.Parse(time.RFC3339, c.Instant)
				if err != nil {
					t.Fatal(err)
				}
				r = period.Containing(kind, at, loc)
			}

			if r.Kind != kind {
				t.Errorf("kind = %s", r.Kind)
			}
			checkBounds(t, "range", r, c.From, c.To)
			if c.Hours != 0 {
				if got := r.To.Sub(r.From).Hours(); got != c.Hours {
					t.Errorf("hours = %v, want %v", got, c.Hours)
				}
			}
			if c.Previous != nil {
				checkBounds(t, "previous", r.Previous(), c.Previous.From, c.Previous.To)
			}
			if c.Next != nil {
				checkBounds(t, "next", r.Next(), c.Next.From, c.Next.To)
			}
		})
	}
}

func TestPreviousEndsWhereCurrentStarts(t *testing.T) {
	loc, _ := time.LoadLocation("Europe/Kyiv")
	at := time.Date(2026, 3, 29, 12, 0, 0, 0, loc)
	for _, k := range period.Kinds {
		r := period.Containing(k, at, loc)
		if !r.Previous().To.Equal(r.From) || !r.Next().From.Equal(r.To) {
			t.Errorf("%s: previous/next do not touch %v", k, r)
		}
		if !r.Contains(at) || r.Contains(r.To) || !r.Contains(r.From) {
			t.Errorf("%s: Contains is not half-open", k)
		}
	}
}

func TestParse_DefaultsToTodayInTheOrganizationZone(t *testing.T) {
	ny, _ := time.LoadLocation("America/New_York")
	now := time.Date(2026, 5, 1, 2, 0, 0, 0, time.UTC) // 30 April in New York
	r, err := period.Parse("day", "", now, ny)
	if err != nil {
		t.Fatal(err)
	}
	checkBounds(t, "today", r, "2026-04-30T00:00:00-04:00", "2026-05-01T00:00:00-04:00")
}

func TestParse_Invalid(t *testing.T) {
	cases := map[string]struct{ kind, date, field string }{
		"unknown kind":     {"decade", "2026-01-01", "period"},
		"missing kind":     {"", "", "period"},
		"not a date":       {"week", "29.03.2026", "date"},
		"impossible date":  {"week", "2026-02-30", "date"},
		"date with a time": {"week", "2026-03-29T10:00:00Z", "date"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := period.Parse(tc.kind, tc.date, time.Now(), time.UTC)
			fields := period.InvalidFields(err)
			if len(fields) != 1 || fields[0].Field != tc.field || fields[0].Code != "invalid" {
				t.Fatalf("fields = %+v (err %v)", fields, err)
			}
		})
	}
}

func TestRangeJSON(t *testing.T) {
	loc, _ := time.LoadLocation("Europe/Kyiv")
	r, _ := period.Parse("quarter", "2026-05-14", time.Time{}, loc)
	got, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"period":"quarter","from":"2026-04-01T00:00:00+03:00","to":"2026-07-01T00:00:00+03:00"}`
	if string(got) != want {
		t.Fatalf("json = %s, want %s", got, want)
	}
}
