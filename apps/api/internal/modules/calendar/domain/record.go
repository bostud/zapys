// Package domain holds the calendar model: records of who gets which service
// when, their status, and the rule of what counts as a visit (calendar spec).
package domain

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

// ID identifies a record; OrgID the organization; PersonID and ServiceID
// refer to the people and services modules (no cross-module keys).
type (
	ID        string
	OrgID     string
	PersonID  string
	ServiceID string
)

// Status of a record.
type Status string

const (
	Scheduled Status = "scheduled"
	Cancelled Status = "cancelled"
)

const (
	MinDuration  = 5
	MaxDuration  = 720
	durationStep = 5
	maxNoteRunes = 500
)

var (
	ErrNotFound = errors.New("record not found")
	// ErrStatus: the transition is not allowed from the current status.
	ErrStatus = errors.New("invalid status transition")
)

// FieldError names an invalid input field and a stable reason code.
type FieldError struct{ Field, Code string }

// ValidationError lists every invalid field of an input.
type ValidationError struct{ Fields []FieldError }

func (e *ValidationError) Error() string {
	parts := make([]string, len(e.Fields))
	for i, f := range e.Fields {
		parts[i] = f.Field + ": " + f.Code
	}
	return "invalid record: " + strings.Join(parts, ", ")
}

// Invalid is a ValidationError with one field.
func Invalid(field, code string) error {
	return &ValidationError{Fields: []FieldError{{Field: field, Code: code}}}
}

// Details are a record's validated, editable data.
type Details struct {
	PersonID  PersonID
	ServiceID ServiceID
	StartsAt  time.Time
	// Duration in minutes; Price in minor units, fixed when booked.
	Duration int
	Price    int64
	Note     string
}

// Record is a stored calendar record.
type Record struct {
	ID  ID
	Org OrgID
	Details
	Status    Status
	CreatedAt time.Time
	UpdatedAt time.Time
}

// EndsAt is when the record ends.
func (r Record) EndsAt() time.Time { return r.StartsAt.Add(time.Duration(r.Duration) * time.Minute) }

// IsVisit: a scheduled record that has started (calendar spec «Візит»).
func (r Record) IsVisit(now time.Time) bool {
	return r.Status == Scheduled && !r.StartsAt.After(now)
}

// IsFinished: a scheduled record whose end has passed (calendar-summary spec);
// a record in progress is still upcoming.
func (r Record) IsFinished(now time.Time) bool {
	return r.Status == Scheduled && !r.EndsAt().After(now)
}

// Cancel keeps the record with status cancelled.
func (r Record) Cancel() (Record, error) {
	if r.Status != Scheduled {
		return r, ErrStatus
	}
	r.Status = Cancelled
	return r, nil
}

// Restore makes a cancelled record scheduled again.
func (r Record) Restore() (Record, error) {
	if r.Status != Cancelled {
		return r, ErrStatus
	}
	r.Status = Scheduled
	return r, nil
}

// Draft is unvalidated input for Details.
type Draft Details

// Validate trims the note and checks every field.
func (d Draft) Validate() (Details, error) {
	var fields []FieldError
	add := func(f, c string) { fields = append(fields, FieldError{Field: f, Code: c}) }
	if d.PersonID == "" {
		add("personId", "required")
	}
	if d.ServiceID == "" {
		add("serviceId", "required")
	}
	if d.StartsAt.IsZero() {
		add("startsAt", "required")
	}
	if !ValidDuration(d.Duration) {
		add("durationMinutes", "invalid")
	}
	if d.Price < 0 {
		add("price", "negative")
	}
	note := strings.TrimSpace(d.Note)
	if utf8.RuneCountInString(note) > maxNoteRunes {
		add("note", "too_long")
	}
	if len(fields) > 0 {
		return Details{}, &ValidationError{Fields: fields}
	}
	d.Note = note
	return Details(d), nil
}

// ValidDuration: 5 to 720 minutes in steps of 5.
func ValidDuration(minutes int) bool {
	return minutes >= MinDuration && minutes <= MaxDuration && minutes%durationStep == 0
}
