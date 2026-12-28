// Package domain holds the finance model: a range of dates cut into chart
// buckets with their income and expenses, and income operations (finance
// spec). Dates are midnights in UTC; amounts are minor units.
package domain

import (
	"cmp"
	"slices"
	"time"
)

const (
	// MaxDays is the longest range: 5 years.
	MaxDays = 1827
	// Ranges up to these many days are cut by day and by week.
	maxDaysByDay  = 31
	maxDaysByWeek = 182
)

// ValidationError names the range's wrong bound and a stable reason code.
type ValidationError struct{ Field, Code string }

func (e *ValidationError) Error() string { return "invalid range: " + e.Field + ": " + e.Code }

// Range is the dates From to To, both included.
type Range struct{ From, To time.Time }

// Days is how many dates the range has.
func (r Range) Days() int { return int(r.To.Sub(r.From)/(24*time.Hour)) + 1 }

// Validate rejects a reversed range and one longer than MaxDays.
func (r Range) Validate() error {
	switch {
	case r.From.After(r.To):
		return &ValidationError{Field: "from", Code: "invalid"}
	case r.Days() > MaxDays:
		return &ValidationError{Field: "to", Code: "too_long"}
	}
	return nil
}

// Unit is what one bucket of a chart covers.
type Unit string

const (
	Day   Unit = "day"
	Week  Unit = "week"
	Month Unit = "month"
)

// Unit depends on the range's length, so a chart stays readable.
func (r Range) Unit() Unit {
	switch days := r.Days(); {
	case days <= maxDaysByDay:
		return Day
	case days <= maxDaysByWeek:
		return Week
	}
	return Month
}

// next is the first date of the unit after the one containing d.
func (u Unit) next(d time.Time) time.Time {
	switch u {
	case Week: // from Monday
		return d.AddDate(0, 0, 7-(int(d.Weekday())+6)%7)
	case Month:
		return time.Date(d.Year(), d.Month()+1, 1, 0, 0, 0, 0, time.UTC)
	}
	return d.AddDate(0, 0, 1)
}

// DayAmount is a date's sum.
type DayAmount struct {
	Day    time.Time
	Amount int64
}

// Bucket is one part of the chart: the dates From to To, both included.
type Bucket struct {
	Range
	Income, Expense int64
}

// Summary is a range's chart and its totals, which are the buckets' sums.
type Summary struct {
	Range
	Unit            Unit
	Buckets         []Bucket
	Income, Expense int64
}

// Summarize cuts the range into days, weeks from Monday or calendar months
// (the first and the last one end with the range) and adds up the amounts.
func Summarize(r Range, income, expense []DayAmount) Summary {
	s := Summary{Range: r, Unit: r.Unit()}
	for from := r.From; !from.After(r.To); {
		next := s.Unit.next(from)
		to := next.AddDate(0, 0, -1)
		if to.After(r.To) {
			to = r.To
		}
		s.Buckets = append(s.Buckets, Bucket{Range: Range{From: from, To: to}})
		from = next
	}
	for _, d := range income {
		if b := s.bucket(d.Day); b != nil {
			b.Income += d.Amount
			s.Income += d.Amount
		}
	}
	for _, d := range expense {
		if b := s.bucket(d.Day); b != nil {
			b.Expense += d.Amount
			s.Expense += d.Amount
		}
	}
	return s
}

// bucket is the one with the date, nil if it is outside the range.
func (s *Summary) bucket(day time.Time) *Bucket {
	i := slices.IndexFunc(s.Buckets, func(b Bucket) bool { return !day.Before(b.From) && !day.After(b.To) })
	if i < 0 {
		return nil
	}
	return &s.Buckets[i]
}

// Kind is where an income operation comes from.
type Kind string

const (
	Sale  Kind = "sale"
	Visit Kind = "visit"
)

// Operation is one income operation; Service is empty for sales.
type Operation struct {
	Kind    Kind
	ID      string
	At      time.Time
	Amount  int64
	Person  string
	Service string
}

// MergeLatest joins lists of operations, latest first; operations of one
// moment go by kind and then by id downwards, so pages never overlap.
func MergeLatest(lists ...[]Operation) []Operation {
	all := slices.Concat(lists...)
	slices.SortFunc(all, func(a, b Operation) int {
		return cmp.Or(b.At.Compare(a.At), cmp.Compare(a.Kind, b.Kind), cmp.Compare(b.ID, a.ID))
	})
	return all
}
