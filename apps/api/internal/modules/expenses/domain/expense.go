// Package domain holds the expenses model: what the organization spent, on
// which date and on what (expenses spec). Dates are midnights in UTC.
package domain

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

// ID identifies an expense; OrgID its organization.
type (
	ID    string
	OrgID string
)

const maxPurposeRunes = 200

// ErrNotFound: no such expense in the organization.
var ErrNotFound = errors.New("expense not found")

// FieldError names an invalid input field and a stable reason code.
type FieldError struct{ Field, Code string }

// ValidationError lists every invalid field of an input.
type ValidationError struct{ Fields []FieldError }

func (e *ValidationError) Error() string {
	parts := make([]string, len(e.Fields))
	for i, f := range e.Fields {
		parts[i] = f.Field + ": " + f.Code
	}
	return "invalid expense: " + strings.Join(parts, ", ")
}

// Details are an expense's validated, editable data.
type Details struct {
	SpentOn time.Time
	// Amount in minor units, always positive.
	Amount  int64
	Purpose string
}

// Expense is a stored expense.
type Expense struct {
	ID  ID
	Org OrgID
	Details
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Draft is unvalidated input for Details.
type Draft Details

// Validate trims the purpose and checks every field; today is the current
// date in the organization's zone.
func (d Draft) Validate(today time.Time) (Details, error) {
	var fields []FieldError
	add := func(f, c string) { fields = append(fields, FieldError{Field: f, Code: c}) }
	switch {
	case d.SpentOn.IsZero():
		add("spentOn", "required")
	case d.SpentOn.After(today):
		add("spentOn", "future")
	}
	if d.Amount <= 0 {
		add("amount", "not_positive")
	}
	d.Purpose = strings.TrimSpace(d.Purpose)
	switch {
	case d.Purpose == "":
		add("purpose", "required")
	case utf8.RuneCountInString(d.Purpose) > maxPurposeRunes:
		add("purpose", "too_long")
	}
	if len(fields) > 0 {
		return Details{}, &ValidationError{Fields: fields}
	}
	return Details(d), nil
}

// Today is the calendar date of now in loc.
func Today(now time.Time, loc *time.Location) time.Time {
	y, m, d := now.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// Filter selects expenses; every set condition must hold. Bounds are
// inclusive, nil means no bound.
type Filter struct {
	From, To *time.Time
	Min, Max *int64
	// Search is a part of the purpose, whatever its case.
	Search string
}

// Validate rejects bounds given the wrong way round.
func (f Filter) Validate() error {
	var fields []FieldError
	if f.From != nil && f.To != nil && f.From.After(*f.To) {
		fields = append(fields, FieldError{Field: "from", Code: "invalid"})
	}
	if f.Min != nil && f.Max != nil && *f.Min > *f.Max {
		fields = append(fields, FieldError{Field: "minAmount", Code: "invalid"})
	}
	if len(fields) > 0 {
		return &ValidationError{Fields: fields}
	}
	return nil
}
