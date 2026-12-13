// Package domain holds the service catalog model: what the organization
// provides, at what price and for how long (service-catalog spec).
package domain

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

// ID identifies a service; OrgID the organization that owns it.
type (
	ID    string
	OrgID string
)

const (
	maxNameRunes = 100
	MinDuration  = 5
	MaxDuration  = 720
	DurationStep = 5
)

var (
	ErrNotFound  = errors.New("service not found")
	ErrNameTaken = errors.New("service name taken")
	// ErrInactive: the service exists but cannot be booked.
	ErrInactive = errors.New("service inactive")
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
	return "invalid service: " + strings.Join(parts, ", ")
}

// Details are a service's validated, editable data.
type Details struct {
	Name string
	// Price in minor units of the organization's currency.
	Price int64
	// Duration in minutes.
	Duration int
}

// Service is a stored service.
type Service struct {
	ID  ID
	Org OrgID
	Details
	Active    bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Draft is unvalidated input for Details.
type Draft Details

// Validate trims the name and checks every field.
func (d Draft) Validate() (Details, error) {
	var fields []FieldError
	name := strings.TrimSpace(d.Name)
	switch {
	case name == "":
		fields = append(fields, FieldError{"name", "required"})
	case utf8.RuneCountInString(name) > maxNameRunes:
		fields = append(fields, FieldError{"name", "too_long"})
	}
	if d.Price < 0 {
		fields = append(fields, FieldError{"price", "negative"})
	}
	if !ValidDuration(d.Duration) {
		fields = append(fields, FieldError{"durationMinutes", "invalid"})
	}
	if len(fields) > 0 {
		return Details{}, &ValidationError{Fields: fields}
	}
	return Details{Name: name, Price: d.Price, Duration: d.Duration}, nil
}

// ValidDuration: 5 to 720 minutes in steps of 5.
func ValidDuration(minutes int) bool {
	return minutes >= MinDuration && minutes <= MaxDuration && minutes%DurationStep == 0
}

// NameKey is what makes names unique in an organization: case and edge
// spaces do not count.
func NameKey(name string) string { return strings.ToLower(strings.TrimSpace(name)) }
