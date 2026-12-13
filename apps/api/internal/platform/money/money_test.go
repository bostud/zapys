package money_test

import (
	"encoding/json"
	"testing"

	"github.com/bostud/zapys/apps/api/internal/platform/money"
)

func TestAmountJSON(t *testing.T) {
	got, err := json.Marshal(money.Of(35050, "UAH"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != `{"amount":35050,"currency":"UAH"}` {
		t.Fatalf("json = %s", got)
	}
}

func TestInput(t *testing.T) {
	cases := []struct {
		body    string
		want    int64
		set     bool
		errCode string // for a non-negative amount
		negCode string // when negatives are allowed
	}{
		{`{"price":35050}`, 35050, true, "", ""},
		{`{"price":0}`, 0, true, "", ""},
		{`{}`, 0, false, "", ""},
		{`{"price":null}`, 0, false, "", ""},
		{`{"price":-100}`, -100, true, "negative", ""},
		{`{"price":350.5}`, 0, true, "invalid", "invalid"},
		{`{"price":"350"}`, 0, true, "invalid", "invalid"},
		{`{"price":1e30}`, 0, true, "invalid", "invalid"},
	}
	for _, tc := range cases {
		t.Run(tc.body, func(t *testing.T) {
			var in struct {
				Price money.Input `json:"price"`
			}
			if err := json.Unmarshal([]byte(tc.body), &in); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if in.Price.Set() != tc.set {
				t.Fatalf("set = %v", in.Price.Set())
			}
			if in.Price.Value() != tc.want {
				t.Fatalf("value = %d, want %d", in.Price.Value(), tc.want)
			}
			check := func(got *money.FieldError, want string) {
				t.Helper()
				switch {
				case want == "" && got != nil:
					t.Fatalf("unexpected error %+v", got)
				case want != "" && (got == nil || got.Field != "price" || got.Code != want):
					t.Fatalf("error = %+v, want price/%s", got, want)
				}
			}
			check(in.Price.NonNegative("price"), tc.errCode)
			check(in.Price.Valid("price"), tc.negCode)
		})
	}
}

func TestInput_Check(t *testing.T) {
	type body struct {
		Price money.Input `json:"price"`
	}
	cases := []struct {
		json     string
		required bool
		code     string
	}{
		{`{"price":100}`, true, ""},
		{`{}`, false, ""},
		{`{}`, true, "required"},
		{`{"price":null}`, false, "required"},
		{`{"price":-1}`, false, "negative"},
		{`{"price":"1"}`, false, "invalid"},
	}
	for _, tc := range cases {
		var b body
		if err := json.Unmarshal([]byte(tc.json), &b); err != nil {
			t.Fatal(err)
		}
		fe := b.Price.Check("price", tc.required)
		if (tc.code == "") != (fe == nil) || (fe != nil && fe.Code != tc.code) {
			t.Errorf("%s required=%v: %v, want %q", tc.json, tc.required, fe, tc.code)
		}
	}
}
