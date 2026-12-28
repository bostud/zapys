package httpjson_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/bostud/zapys/apps/api/internal/platform/httpjson"
)

type body struct {
	N httpjson.Int  `json:"n"`
	T httpjson.Time `json:"t"`
}

func decodeBody(t *testing.T, s string) body {
	t.Helper()
	var b body
	if err := json.Unmarshal([]byte(s), &b); err != nil {
		t.Fatalf("%s: %v", s, err)
	}
	return b
}

func TestInt(t *testing.T) {
	cases := []struct {
		json     string
		required bool
		want     int
		code     string // "" = valid
	}{
		{`{"n":90}`, true, 90, ""},
		{`{}`, false, 0, ""},
		{`{}`, true, 0, "required"},
		{`{"n":null}`, false, 0, "required"},
		{`{"n":"90"}`, false, 0, "invalid"},
		{`{"n":1.5}`, false, 0, "invalid"},
	}
	for _, tc := range cases {
		b := decodeBody(t, tc.json)
		fe := b.N.Check("n", tc.required)
		switch {
		case tc.code == "" && fe != nil:
			t.Errorf("%s: unexpected %v", tc.json, fe)
		case tc.code != "" && (fe == nil || fe.Code != tc.code || fe.Field != "n"):
			t.Errorf("%s: got %v, want %s", tc.json, fe, tc.code)
		case tc.code == "" && b.N.Value != tc.want:
			t.Errorf("%s: value %d", tc.json, b.N.Value)
		}
	}
}

func TestTime(t *testing.T) {
	b := decodeBody(t, `{"t":"2026-05-14T10:00:00+03:00"}`)
	if fe := b.T.Check("t", true); fe != nil || !b.T.Value.Equal(time.Date(2026, 5, 14, 7, 0, 0, 0, time.UTC)) || !b.T.Set {
		t.Fatalf("valid time = %+v %v", b.T, fe)
	}
	if fe := decodeBody(t, `{"t":"2026-05-14 10:00"}`).T.Check("t", false); fe == nil || fe.Code != "invalid" {
		t.Fatalf("bad time = %v", fe)
	}
	if fe := decodeBody(t, `{"t":5}`).T.Check("t", false); fe == nil || fe.Code != "invalid" {
		t.Fatalf("number = %v", fe)
	}
	if fe := decodeBody(t, `{}`).T.Check("t", true); fe == nil || fe.Code != "required" {
		t.Fatalf("missing = %v", fe)
	}
	if fe := decodeBody(t, `{"t":null}`).T.Check("t", false); fe == nil || fe.Code != "required" {
		t.Fatalf("null = %v", fe)
	}
}

func TestDate(t *testing.T) {
	type body struct {
		D httpjson.Date `json:"d"`
	}
	cases := []struct {
		json     string
		required bool
		code     string
	}{
		{`{"d":"2026-05-14"}`, true, ""},
		{`{}`, false, ""},
		{`{}`, true, "required"},
		{`{"d":null}`, false, "required"},
		{`{"d":"2026-02-30"}`, false, "invalid"},
		{`{"d":"2026-05-14T10:00:00Z"}`, false, "invalid"},
		{`{"d":20260514}`, false, "invalid"},
	}
	for _, tc := range cases {
		var b body
		if err := json.Unmarshal([]byte(tc.json), &b); err != nil {
			t.Fatal(err)
		}
		fe := b.D.Check("d", tc.required)
		if got := codeOf(fe); got != tc.code {
			t.Errorf("%s: code %q, want %q", tc.json, got, tc.code)
		}
		if tc.json == `{"d":"2026-05-14"}` && !b.D.Value.Equal(time.Date(2026, 5, 14, 0, 0, 0, 0, time.UTC)) {
			t.Errorf("value = %v", b.D.Value)
		}
	}
}

func codeOf(fe *httpjson.FieldError) string {
	if fe == nil {
		return ""
	}
	return fe.Code
}
