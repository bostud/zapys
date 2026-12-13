// Package money is the API's wire format for money (organization-data-access
// spec): integer minor units (kopiyky, cents) in the organization's currency.
// Only HTTP adapters use it; domain arithmetic works on plain int64.
package money

import (
	"bytes"
	"encoding/json"
	"strconv"

	"github.com/bostud/zapys/apps/api/internal/platform/httpjson"
)

// FieldError is the API's invalid-field entry.
type FieldError = httpjson.FieldError

// Amount is a sum in a response: {"amount": 35050, "currency": "UAH"}.
type Amount struct {
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
}

// Of builds a response amount.
func Of(minor int64, currency string) Amount { return Amount{Amount: minor, Currency: currency} }

// Input is an amount in a request body: a JSON integer of minor units. It
// never fails decoding, so a bad value becomes a 422 field error instead of
// a 400 for the whole body.
type Input struct {
	value   int64
	present bool
	set     bool
	bad     bool
}

func (in *Input) UnmarshalJSON(b []byte) error {
	if bytes.Equal(b, []byte("null")) {
		*in = Input{present: true}
		return nil
	}
	v, err := strconv.ParseInt(string(b), 10, 64)
	*in = Input{value: v, present: true, set: true, bad: err != nil}
	if in.bad {
		in.value = 0
	}
	return nil
}

// Present reports whether the key was in the body, null included.
func (in Input) Present() bool { return in.present }

// Set reports whether the field was present and not null.
func (in Input) Set() bool { return in.set }

// Value is the amount in minor units (0 if absent or invalid).
func (in Input) Value() int64 { return in.value }

// Valid returns a field error if the value is not an integer (negatives
// allowed, e.g. a stock correction), else nil.
func (in Input) Valid(field string) *FieldError {
	if in.bad {
		return &FieldError{Field: field, Code: "invalid"}
	}
	return nil
}

// NonNegative returns a field error for a non-integer or negative value
// (prices and costs), else nil.
func (in Input) NonNegative(field string) *FieldError {
	if fe := in.Valid(field); fe != nil {
		return fe
	}
	if in.value < 0 {
		return &FieldError{Field: field, Code: "negative"}
	}
	return nil
}

// Check is NonNegative, plus "required" when the amount is missing although
// required, or null (a present null never clears an amount).
func (in Input) Check(field string, required bool) *FieldError {
	if fe := in.NonNegative(field); fe != nil {
		return fe
	}
	if (required || in.present) && !in.set {
		return &FieldError{Field: field, Code: "required"}
	}
	return nil
}

var _ json.Unmarshaler = (*Input)(nil)
