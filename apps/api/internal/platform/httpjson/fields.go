package httpjson

import (
	"bytes"
	"encoding/json"
	"strconv"
	"time"
)

// presence is shared by request fields that never fail decoding: a bad value
// becomes a 422 field error instead of a 400 for the whole body.
type presence struct {
	// Present: the key was in the body (null included). Set: with a valid
	// value. Bad: with a value of the wrong form.
	Present, Set, Bad bool
}

// Check returns "invalid" for a bad value, and "required" when the value is
// missing although required, or null (a present null never clears it).
func (p presence) Check(field string, required bool) *FieldError {
	switch {
	case p.Bad:
		return &FieldError{Field: field, Code: "invalid"}
	case (required || p.Present) && !p.Set:
		return &FieldError{Field: field, Code: "required"}
	}
	return nil
}

// Int is an integer request field, e.g. a duration in minutes.
type Int struct {
	presence
	Value int
}

func (in *Int) UnmarshalJSON(b []byte) error {
	*in = Int{presence: presence{Present: true}}
	if bytes.Equal(b, []byte("null")) {
		return nil
	}
	v, err := strconv.Atoi(string(b))
	in.Value, in.Set, in.Bad = v, err == nil, err != nil
	return nil
}

// Time is an RFC 3339 time request field.
type Time struct {
	presence
	Value time.Time
}

func (t *Time) UnmarshalJSON(b []byte) error {
	*t = Time{presence: presence{Present: true}}
	if bytes.Equal(b, []byte("null")) {
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		t.Bad = true
		return nil
	}
	v, err := time.Parse(time.RFC3339, s)
	t.Value, t.Set, t.Bad = v, err == nil, err != nil
	return nil
}

// Date is a calendar date request field (YYYY-MM-DD); Value is its midnight
// in UTC.
type Date struct {
	presence
	Value time.Time
}

func (d *Date) UnmarshalJSON(b []byte) error {
	*d = Date{presence: presence{Present: true}}
	if bytes.Equal(b, []byte("null")) {
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		d.Bad = true
		return nil
	}
	v, err := time.Parse(time.DateOnly, s)
	d.Value, d.Set, d.Bad = v, err == nil, err != nil
	return nil
}

var (
	_ json.Unmarshaler = (*Int)(nil)
	_ json.Unmarshaler = (*Time)(nil)
	_ json.Unmarshaler = (*Date)(nil)
)
