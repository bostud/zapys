// Package httpjson writes JSON responses and the API's single error format
// (user-auth spec, "Єдиний формат помилок API"):
//
//	{"error":{"code":"<code>","message":"<text>","fields":[{"field":"…","code":"…"}]}}
//
// Error bodies carry only a stable code and a user-facing message; callers
// never pass internal errors here, so SQL, stacks or tokens cannot leak.
package httpjson

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

// MaxBodyBytes caps a JSON request body; API inputs are small forms.
const MaxBodyBytes = 64 << 10

// FieldError names one invalid input field and why it is invalid.
type FieldError struct {
	Field string `json:"field"`
	Code  string `json:"code"`
}

type errorEnvelope struct {
	Error errorPayload `json:"error"`
}

type errorPayload struct {
	Code    string       `json:"code"`
	Message string       `json:"message"`
	Fields  []FieldError `json:"fields,omitempty"`
}

// WriteJSON writes body as JSON with the given status. API responses are
// never cacheable.
func WriteJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// WriteError writes an error response with a stable code and a message.
func WriteError(w http.ResponseWriter, status int, code, message string) {
	WriteJSON(w, status, errorEnvelope{Error: errorPayload{Code: code, Message: message}})
}

// WriteValidation writes 422 validation_failed listing every invalid field.
func WriteValidation(w http.ResponseWriter, fields []FieldError) {
	WriteJSON(w, http.StatusUnprocessableEntity, errorEnvelope{Error: errorPayload{
		Code:    "validation_failed",
		Message: "Перевірте введені дані",
		Fields:  fields,
	}})
}

// WriteInternal writes a generic 500. Log the cause before calling it.
func WriteInternal(w http.ResponseWriter) {
	WriteError(w, http.StatusInternalServerError, "internal", "Сталася помилка. Спробуйте ще раз")
}

// Decode reads one JSON object from the request body into v. Unknown fields
// are ignored. On a malformed, oversized or non-object body it writes
// 400 invalid_json and returns false.
func Decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxBodyBytes))
	err := dec.Decode(v)
	if err == nil {
		if _, extra := dec.Token(); !errors.Is(extra, io.EOF) {
			err = errors.New("trailing data")
		}
	}
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_json", "Некоректний запит")
		return false
	}
	return true
}
