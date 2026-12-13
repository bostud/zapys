// Package domain holds the organization model and its rules: the workspace all
// user data belongs to, with the currency money is counted in and the time
// zone periods are computed in.
package domain

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

// ID identifies an organization.
type ID string

// OwnerID is the identity user who owns the organization (opaque here).
type OwnerID string

const (
	DefaultCurrency = "UAH"
	DefaultTimezone = "Europe/Kyiv"
	maxNameRunes    = 100
)

// SupportedCurrencies are the ISO 4217 codes an organization may use.
var SupportedCurrencies = []string{"UAH", "USD", "EUR", "PLN"}

var (
	ErrExists   = errors.New("organization already exists")
	ErrNotFound = errors.New("organization not found")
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
	return "invalid organization: " + strings.Join(parts, ", ")
}

// Settings are the user-editable attributes (currency only at creation).
type Settings struct {
	Name     string
	Currency string
	Timezone string
}

// Location is the organization's time zone.
func (s Settings) Location() (*time.Location, error) { return loadZone(s.Timezone) }

// Organization is a stored organization.
type Organization struct {
	ID    ID
	Owner OwnerID
	Settings
	CreatedAt time.Time
	UpdatedAt time.Time
}

// CreateInput is a creation request; nil means "use the default".
type CreateInput struct {
	Name     string
	Currency *string
	Timezone *string
}

// UpdateInput is a partial update; nil leaves a field unchanged.
type UpdateInput struct {
	Name     *string
	Timezone *string
	// Currency is accepted only when equal to the current one.
	Currency *string
}

// NewSettings validates a creation request and fills in defaults.
func NewSettings(in CreateInput) (Settings, error) {
	var v validator
	s := Settings{
		Name:     v.name(in.Name),
		Currency: DefaultCurrency,
		Timezone: DefaultTimezone,
	}
	if in.Currency != nil {
		s.Currency = v.currency(*in.Currency)
	}
	if in.Timezone != nil {
		s.Timezone = v.timezone(*in.Timezone)
	}
	return s, v.err()
}

// Apply returns the organization with the update applied, or a
// ValidationError. The currency never changes after creation.
func (o Organization) Apply(in UpdateInput) (Organization, error) {
	var v validator
	if in.Name != nil {
		o.Name = v.name(*in.Name)
	}
	if in.Timezone != nil {
		o.Timezone = v.timezone(*in.Timezone)
	}
	if in.Currency != nil && *in.Currency != o.Currency {
		v.add("currency", "immutable")
	}
	return o, v.err()
}

type validator struct{ fields []FieldError }

func (v *validator) add(field, code string) {
	v.fields = append(v.fields, FieldError{Field: field, Code: code})
}

func (v *validator) err() error {
	if len(v.fields) == 0 {
		return nil
	}
	return &ValidationError{Fields: v.fields}
}

func (v *validator) name(raw string) string {
	name := strings.TrimSpace(raw)
	switch {
	case name == "":
		v.add("name", "required")
	case utf8.RuneCountInString(name) > maxNameRunes:
		v.add("name", "too_long")
	}
	return name
}

func (v *validator) currency(code string) string {
	for _, c := range SupportedCurrencies {
		if c == code {
			return code
		}
	}
	v.add("currency", "unsupported")
	return code
}

func (v *validator) timezone(name string) string {
	if _, err := loadZone(name); err != nil {
		v.add("timezone", "invalid")
	}
	return name
}

// loadZone accepts only IANA names: time.LoadLocation also takes "" and
// "Local" (the server's zone), which must not leak into organization data.
func loadZone(name string) (*time.Location, error) {
	if name == "" || name == "Local" {
		return nil, errors.New("not an IANA time zone")
	}
	return time.LoadLocation(name)
}
