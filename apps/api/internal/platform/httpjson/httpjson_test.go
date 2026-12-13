package httpjson_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bostud/zapys/apps/api/internal/platform/httpjson"
)

type errorBody struct {
	Error struct {
		Code    string                `json:"code"`
		Message string                `json:"message"`
		Fields  []httpjson.FieldError `json:"fields"`
	} `json:"error"`
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) errorBody {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", cc)
	}
	var b errorBody
	if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return b
}

func TestWriteError_Shape(t *testing.T) {
	rec := httptest.NewRecorder()
	httpjson.WriteError(rec, http.StatusUnauthorized, "unauthenticated", "Потрібно увійти")

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", rec.Code)
	}
	b := decode(t, rec)
	if b.Error.Code != "unauthenticated" || b.Error.Message != "Потрібно увійти" {
		t.Fatalf("body = %s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), `"fields"`) {
		t.Fatalf("non-validation error must not carry fields: %s", rec.Body.String())
	}
}

func TestWriteValidation_ListsFields(t *testing.T) {
	rec := httptest.NewRecorder()
	httpjson.WriteValidation(rec, []httpjson.FieldError{
		{Field: "name", Code: "required"},
		{Field: "currency", Code: "unsupported"},
	})

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", rec.Code)
	}
	b := decode(t, rec)
	if b.Error.Code != "validation_failed" || b.Error.Message == "" {
		t.Fatalf("body = %s", rec.Body.String())
	}
	want := []httpjson.FieldError{{Field: "name", Code: "required"}, {Field: "currency", Code: "unsupported"}}
	if len(b.Error.Fields) != len(want) || b.Error.Fields[0] != want[0] || b.Error.Fields[1] != want[1] {
		t.Fatalf("fields = %+v, want %+v", b.Error.Fields, want)
	}
}

func TestWriteInternal_HidesDetails(t *testing.T) {
	rec := httptest.NewRecorder()
	httpjson.WriteInternal(rec)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", rec.Code)
	}
	b := decode(t, rec)
	if b.Error.Code != "internal" {
		t.Fatalf("code = %q", b.Error.Code)
	}
}

func TestWriteJSON(t *testing.T) {
	rec := httptest.NewRecorder()
	httpjson.WriteJSON(rec, http.StatusCreated, map[string]string{"id": "1"})

	if rec.Code != http.StatusCreated || strings.TrimSpace(rec.Body.String()) != `{"id":"1"}` {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
}

func TestDecode_ReadsJSONBody(t *testing.T) {
	var in struct {
		Name *string `json:"name"`
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"Ліна","extra":1}`))
	if !httpjson.Decode(rec, req, &in) {
		t.Fatalf("Decode failed: %s", rec.Body)
	}
	if in.Name == nil || *in.Name != "Ліна" {
		t.Fatalf("name = %v", in.Name)
	}
}

func TestDecode_RejectsBadBodies(t *testing.T) {
	for name, body := range map[string]string{
		"malformed":      `{"name":`,
		"not an object":  `["a"]`,
		"trailing data":  `{"name":"a"} {"name":"b"}`,
		"empty":          ``,
		"over the limit": `{"name":"` + strings.Repeat("a", 1<<20) + `"}`,
	} {
		t.Run(name, func(t *testing.T) {
			var in struct {
				Name string `json:"name"`
			}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
			if httpjson.Decode(rec, req, &in) {
				t.Fatal("Decode accepted a bad body")
			}
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", rec.Code)
			}
			if got := decode(t, rec).Error.Code; got != "invalid_json" {
				t.Fatalf("code = %q, want invalid_json", got)
			}
		})
	}
}
