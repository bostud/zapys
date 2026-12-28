package domain_test

import (
	"errors"
	"testing"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/finance/domain"
)

func date(s string) time.Time {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return d
}

func rng(from, to string) domain.Range { return domain.Range{From: date(from), To: date(to)} }

func TestRangeValidate(t *testing.T) {
	cases := []struct {
		r     domain.Range
		field string
	}{
		{rng("2026-05-14", "2026-05-14"), ""},
		{rng("2024-01-01", "2028-12-31"), ""}, // 1827 days
		{rng("2024-01-01", "2029-01-01"), "to"},
		{rng("2016-01-01", "2026-01-01"), "to"},
		{rng("2026-05-14", "2026-05-01"), "from"},
	}
	for _, tc := range cases {
		err := tc.r.Validate()
		var ve *domain.ValidationError
		switch {
		case tc.field == "" && err != nil:
			t.Errorf("%v: %v", tc.r, err)
		case tc.field != "" && (!errors.As(err, &ve) || ve.Field != tc.field):
			t.Errorf("%v: %v, want %s", tc.r, err, tc.field)
		}
	}
}

func TestSummarize_Units(t *testing.T) {
	cases := []struct {
		r        domain.Range
		unit     domain.Unit
		buckets  int
		firstEnd string
		lastFrom string
	}{
		{rng("2026-05-14", "2026-05-14"), domain.Day, 1, "2026-05-14", "2026-05-14"},
		{rng("2026-05-01", "2026-05-31"), domain.Day, 31, "2026-05-01", "2026-05-31"},
		{rng("2026-05-01", "2026-06-01"), domain.Week, 6, "2026-05-03", "2026-06-01"},
		{rng("2026-04-01", "2026-05-31"), domain.Week, 9, "2026-04-05", "2026-05-25"},
		{rng("2026-01-01", "2026-07-01"), domain.Week, 27, "2026-01-04", "2026-06-29"}, // 182 days
		{rng("2026-01-01", "2026-07-02"), domain.Month, 7, "2026-01-31", "2026-07-01"}, // 183 days
		{rng("2026-01-01", "2026-12-31"), domain.Month, 12, "2026-01-31", "2026-12-01"},
		{rng("2025-11-20", "2026-12-05"), domain.Month, 14, "2025-11-30", "2026-12-01"},
	}
	for _, tc := range cases {
		s := domain.Summarize(tc.r, nil, nil)
		if s.Unit != tc.unit || len(s.Buckets) != tc.buckets {
			t.Errorf("%v: %s × %d, want %s × %d", tc.r, s.Unit, len(s.Buckets), tc.unit, tc.buckets)
			continue
		}
		first, last := s.Buckets[0], s.Buckets[len(s.Buckets)-1]
		if !first.From.Equal(tc.r.From) || !first.To.Equal(date(tc.firstEnd)) || !last.From.Equal(date(tc.lastFrom)) || !last.To.Equal(tc.r.To) {
			t.Errorf("%v: first %v, last %v", tc.r, first, last)
		}
		for i := 1; i < len(s.Buckets); i++ {
			if !s.Buckets[i].From.Equal(s.Buckets[i-1].To.AddDate(0, 0, 1)) {
				t.Errorf("%v: gap before bucket %d", tc.r, i)
			}
		}
	}
}

func TestSummarize_Amounts(t *testing.T) {
	income := []domain.DayAmount{{Day: date("2026-04-01"), Amount: 100}, {Day: date("2026-04-05"), Amount: 200}, {Day: date("2026-05-31"), Amount: 400}}
	income = append(income, domain.DayAmount{Day: date("2026-04-05"), Amount: 1000}) // a second source
	expense := []domain.DayAmount{{Day: date("2026-04-06"), Amount: 50}}
	s := domain.Summarize(rng("2026-04-01", "2026-05-31"), income, expense)
	if s.Income != 1700 || s.Expense != 50 {
		t.Fatalf("totals = %d %d", s.Income, s.Expense)
	}
	var in, out int64
	for _, b := range s.Buckets {
		in, out = in+b.Income, out+b.Expense
	}
	if in != s.Income || out != s.Expense {
		t.Fatalf("buckets sum to %d %d", in, out)
	}
	if s.Buckets[0].Income != 1300 || s.Buckets[0].Expense != 0 || s.Buckets[1].Expense != 50 || s.Buckets[8].Income != 400 {
		t.Fatalf("buckets = %+v", s.Buckets)
	}
}

func TestMergeLatest(t *testing.T) {
	at := func(h int) time.Time { return time.Date(2026, 5, 14, h, 0, 0, 0, time.UTC) }
	visits := []domain.Operation{{Kind: domain.Visit, ID: "b", At: at(10)}, {Kind: domain.Visit, ID: "a", At: at(10)}, {Kind: domain.Visit, ID: "c", At: at(8)}}
	sales := []domain.Operation{{Kind: domain.Sale, ID: "z", At: at(12)}, {Kind: domain.Sale, ID: "y", At: at(10)}}
	got := domain.MergeLatest(visits, sales)
	want := "z y b a c"
	s := ""
	for i, o := range got {
		if i > 0 {
			s += " "
		}
		s += o.ID
	}
	if s != want {
		t.Fatalf("merged = %s, want %s", s, want)
	}
}
