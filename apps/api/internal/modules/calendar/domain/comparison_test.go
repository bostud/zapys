package domain_test

import (
	"testing"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/calendar/domain"
)

func TestDiff(t *testing.T) {
	d := domain.DiffOf(1200000, 1000000)
	if d.Abs != 200000 || d.Percent == nil || *d.Percent != 20 {
		t.Fatalf("diff = %+v", d)
	}
	down := domain.DiffOf(3, 4)
	if down.Abs != -1 || *down.Percent != -25 {
		t.Fatalf("down = %+v %v", down, *down.Percent)
	}
	zero := domain.DiffOf(5, 0)
	if zero.Abs != 5 || zero.Percent != nil {
		t.Fatalf("zero base = %+v", zero)
	}
	if same := domain.DiffOf(0, 0); same.Abs != 0 || same.Percent != nil {
		t.Fatalf("both zero = %+v", same)
	}
}

func TestMetrics_AverageCheckRounds(t *testing.T) {
	cases := []struct {
		revenue int64
		records int
		want    int64
	}{
		{100000, 3, 33333}, // 33 333.33
		{200000, 3, 66667}, // 66 666.67
		{5, 2, 3},          // 2.5 rounds half up
		{0, 0, 0},
	}
	for _, tc := range cases {
		m := domain.Metrics{Revenue: tc.revenue, Records: tc.records}
		if got := m.AverageCheck(); got != tc.want {
			t.Errorf("%d/%d = %d, want %d", tc.revenue, tc.records, got, tc.want)
		}
	}
}

func TestCompareMetrics(t *testing.T) {
	a := domain.Metrics{Records: 12, People: 9, Revenue: 1200000, Cancelled: 1}
	b := domain.Metrics{Records: 10, People: 9, Revenue: 1000000, Cancelled: 0}
	c := domain.CompareMetrics(a, b)
	if c.Records.Abs != 2 || *c.Records.Percent != 20 || c.People.Abs != 0 || *c.People.Percent != 0 ||
		c.Revenue.Abs != 200000 || c.AverageCheck.Abs != 0 || c.Cancelled.Abs != 1 || c.Cancelled.Percent != nil {
		t.Fatalf("comparison = %+v", c)
	}
}

func TestTrimToElapsed(t *testing.T) {
	kyiv, _ := time.LoadLocation("Europe/Kyiv")
	at := func(y int, m time.Month, d, h int) time.Time { return time.Date(y, m, d, h, 0, 0, 0, kyiv) }
	cases := []struct {
		name         string
		a, b         domain.Range
		now          time.Time
		wantA, wantB domain.Range
	}{
		{
			name:  "middle of the week",
			a:     domain.Range{From: at(2026, 5, 11, 0), To: at(2026, 5, 18, 0)},
			b:     domain.Range{From: at(2026, 5, 4, 0), To: at(2026, 5, 11, 0)},
			now:   at(2026, 5, 13, 12),
			wantA: domain.Range{From: at(2026, 5, 11, 0), To: at(2026, 5, 13, 12)},
			wantB: domain.Range{From: at(2026, 5, 4, 0), To: at(2026, 5, 6, 12)},
		},
		{
			// 29 March 2026 is 23 hours long in Kyiv: the same wall clock, not the same hours.
			name:  "across the DST change",
			a:     domain.Range{From: at(2026, 3, 30, 0), To: at(2026, 4, 6, 0)},
			b:     domain.Range{From: at(2026, 3, 23, 0), To: at(2026, 3, 30, 0)},
			now:   at(2026, 4, 1, 12),
			wantA: domain.Range{From: at(2026, 3, 30, 0), To: at(2026, 4, 1, 12)},
			wantB: domain.Range{From: at(2026, 3, 23, 0), To: at(2026, 3, 25, 12)},
		},
		{
			name:  "a longer month than B: B stays whole",
			a:     domain.Range{From: at(2026, 3, 1, 0), To: at(2026, 4, 1, 0)},
			b:     domain.Range{From: at(2026, 2, 1, 0), To: at(2026, 3, 1, 0)},
			now:   at(2026, 3, 31, 10),
			wantA: domain.Range{From: at(2026, 3, 1, 0), To: at(2026, 3, 31, 10)},
			wantB: domain.Range{From: at(2026, 2, 1, 0), To: at(2026, 3, 1, 0)},
		},
		{
			name:  "A in the past: whole periods",
			a:     domain.Range{From: at(2026, 5, 4, 0), To: at(2026, 5, 11, 0)},
			b:     domain.Range{From: at(2026, 4, 27, 0), To: at(2026, 5, 4, 0)},
			now:   at(2026, 5, 13, 12),
			wantA: domain.Range{From: at(2026, 5, 4, 0), To: at(2026, 5, 11, 0)},
			wantB: domain.Range{From: at(2026, 4, 27, 0), To: at(2026, 5, 4, 0)},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, b := domain.TrimToElapsed(tc.a, tc.b, tc.now)
			if !a.From.Equal(tc.wantA.From) || !a.To.Equal(tc.wantA.To) {
				t.Errorf("A = %v – %v, want %v – %v", a.From, a.To, tc.wantA.From, tc.wantA.To)
			}
			if !b.From.Equal(tc.wantB.From) || !b.To.Equal(tc.wantB.To) {
				t.Errorf("B = %v – %v, want %v – %v", b.From, b.To, tc.wantB.From, tc.wantB.To)
			}
		})
	}
}
