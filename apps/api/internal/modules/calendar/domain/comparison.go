package domain

import "time"

// Range is a half-open time interval [From, To).
type Range struct{ From, To time.Time }

func (r Range) Contains(t time.Time) bool { return !t.Before(r.From) && t.Before(r.To) }

// Metrics of the records in a period (calendar-comparison spec): records,
// people and revenue count scheduled records only.
type Metrics struct {
	Records   int
	People    int
	Revenue   int64
	Cancelled int
}

// AverageCheck is revenue per record in minor units, rounded half up.
func (m Metrics) AverageCheck() int64 {
	if m.Records == 0 {
		return 0
	}
	n := int64(m.Records)
	return (2*m.Revenue + n) / (2 * n)
}

// Diff is A − B, and the change in percent of B (nil when B is zero).
type Diff struct {
	Abs     int64
	Percent *float64
}

func DiffOf(a, b int64) Diff {
	d := Diff{Abs: a - b}
	if b != 0 {
		p := float64(a-b) / float64(b) * 100
		d.Percent = &p
	}
	return d
}

// MetricsDiff compares every metric.
type MetricsDiff struct {
	Records, People, Revenue, AverageCheck, Cancelled Diff
}

func CompareMetrics(a, b Metrics) MetricsDiff {
	return MetricsDiff{
		Records:      DiffOf(int64(a.Records), int64(b.Records)),
		People:       DiffOf(int64(a.People), int64(b.People)),
		Revenue:      DiffOf(a.Revenue, b.Revenue),
		AverageCheck: DiffOf(a.AverageCheck(), b.AverageCheck()),
		Cancelled:    DiffOf(int64(a.Cancelled), int64(b.Cancelled)),
	}
}

// TrimToElapsed applies «однаковий відрізок»: when A contains now, A ends
// now and B ends at the same day offset and wall clock time (in A's zone),
// never past its own end. Otherwise both stay whole.
func TrimToElapsed(a, b Range, now time.Time) (Range, Range) {
	if !a.Contains(now) {
		return a, b
	}
	loc := a.From.Location()
	n := now.In(loc)
	af := a.From.In(loc)
	days := int(dayNumber(n) - dayNumber(af))
	bf := b.From.In(loc)
	end := time.Date(bf.Year(), bf.Month(), bf.Day()+days, n.Hour(), n.Minute(), n.Second(), n.Nanosecond(), loc)
	if end.After(b.To) {
		end = b.To
	}
	return Range{From: a.From, To: now}, Range{From: b.From, To: end}
}

// dayNumber counts calendar days, ignoring the clock and DST.
func dayNumber(t time.Time) int64 {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC).Unix() / 86400
}
