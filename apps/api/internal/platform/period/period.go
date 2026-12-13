// Package period computes reporting periods (reporting-periods spec): day,
// week (from Monday), month, quarter and year as half-open [From, To) ranges
// in an organization's time zone. Boundaries are built with time.Date in that
// zone, so DST days last 23 or 25 hours. The same examples are checked by the
// web app (repo root testdata/periods.json).
//
// Only HTTP adapters use this package (ADR-0002 keeps platform out of domain
// and app layers): they turn ?period=&date= into From/To and pass those on.
package period

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/bostud/zapys/apps/api/internal/platform/httpjson"
)

// Kind is the length of a period.
type Kind string

const (
	Day     Kind = "day"
	Week    Kind = "week"
	Month   Kind = "month"
	Quarter Kind = "quarter"
	Year    Kind = "year"
)

// Kinds lists every period kind, shortest first.
var Kinds = []Kind{Day, Week, Month, Quarter, Year}

// ParseKind accepts the API names of period kinds.
func ParseKind(s string) (Kind, bool) {
	for _, k := range Kinds {
		if string(k) == s {
			return k, true
		}
	}
	return "", false
}

// Range is one period: From inclusive, To exclusive, both in the zone it was
// computed in.
type Range struct {
	Kind     Kind
	From, To time.Time
}

// Containing returns the period of the given kind that contains instant t,
// as seen in loc.
func Containing(k Kind, t time.Time, loc *time.Location) Range {
	local := t.In(loc)
	y, m, d := local.Date()
	var start time.Time
	switch k {
	case Day:
		start = time.Date(y, m, d, 0, 0, 0, 0, loc)
	case Week:
		sinceMonday := (int(local.Weekday()) + 6) % 7
		start = time.Date(y, m, d-sinceMonday, 0, 0, 0, 0, loc)
	case Month:
		start = time.Date(y, m, 1, 0, 0, 0, 0, loc)
	case Quarter:
		start = time.Date(y, m-(m-1)%3, 1, 0, 0, 0, 0, loc)
	case Year:
		start = time.Date(y, 1, 1, 0, 0, 0, 0, loc)
	default:
		panic("period: unknown kind " + string(k))
	}
	return Range{Kind: k, From: start, To: shift(k, start, 1)}
}

// Previous is the period of the same kind that ends where r starts.
func (r Range) Previous() Range {
	return Range{Kind: r.Kind, From: shift(r.Kind, r.From, -1), To: r.From}
}

// Next is the period of the same kind that starts where r ends.
func (r Range) Next() Range {
	return Range{Kind: r.Kind, From: r.To, To: shift(r.Kind, r.To, 1)}
}

// Contains reports whether t falls in [From, To).
func (r Range) Contains(t time.Time) bool { return !t.Before(r.From) && t.Before(r.To) }

// shift moves a period start by n periods, staying on local midnight.
func shift(k Kind, start time.Time, n int) time.Time {
	y, m, d := start.Date()
	loc := start.Location()
	switch k {
	case Day:
		return time.Date(y, m, d+n, 0, 0, 0, 0, loc)
	case Week:
		return time.Date(y, m, d+7*n, 0, 0, 0, 0, loc)
	case Month:
		return time.Date(y, m+time.Month(n), d, 0, 0, 0, 0, loc)
	case Quarter:
		return time.Date(y, m+time.Month(3*n), d, 0, 0, 0, 0, loc)
	default: // Year
		return time.Date(y+n, m, d, 0, 0, 0, 0, loc)
	}
}

// validationError lists invalid query parameters.
type validationError struct{ fields []httpjson.FieldError }

func (e *validationError) Error() string { return "invalid period" }

// InvalidFields returns the fields of an error from Parse, or nil.
func InvalidFields(err error) []httpjson.FieldError {
	var ve *validationError
	if errors.As(err, &ve) {
		return ve.fields
	}
	return nil
}

// Parse reads the API parameters period (a Kind) and date (YYYY-MM-DD, any
// day inside the period; empty means today in loc). Invalid values give an
// error whose InvalidFields name period and/or date.
func Parse(kind, date string, now time.Time, loc *time.Location) (Range, error) {
	var fields []httpjson.FieldError
	k, ok := ParseKind(kind)
	if !ok {
		fields = append(fields, httpjson.FieldError{Field: "period", Code: "invalid"})
	}
	at := now
	if date != "" {
		d, err := time.ParseInLocation(time.DateOnly, date, loc)
		if err != nil {
			fields = append(fields, httpjson.FieldError{Field: "date", Code: "invalid"})
		}
		// Noon: safely inside the local day whatever DST does at midnight.
		at = d.Add(12 * time.Hour)
	}
	if len(fields) > 0 {
		return Range{}, &validationError{fields: fields}
	}
	return Containing(k, at, loc), nil
}

type rangeJSON struct {
	Period Kind   `json:"period"`
	From   string `json:"from"`
	To     string `json:"to"`
}

// MarshalJSON writes {"period","from","to"} with the zone's UTC offset.
func (r Range) MarshalJSON() ([]byte, error) {
	return json.Marshal(rangeJSON{Period: r.Kind, From: r.From.Format(time.RFC3339), To: r.To.Format(time.RFC3339)})
}
