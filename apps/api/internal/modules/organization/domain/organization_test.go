package domain_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/bostud/zapys/apps/api/internal/modules/organization/domain"
)

func ptr(s string) *string { return &s }

func fieldsOf(t *testing.T, err error) map[string]string {
	t.Helper()
	var ve *domain.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("want *ValidationError, got %v", err)
	}
	got := map[string]string{}
	for _, f := range ve.Fields {
		got[f.Field] = f.Code
	}
	return got
}

func TestNewSettings_Defaults(t *testing.T) {
	s, err := domain.NewSettings(domain.CreateInput{Name: "  Студія Ліна  "})
	if err != nil {
		t.Fatal(err)
	}
	if s.Name != "Студія Ліна" || s.Currency != "UAH" || s.Timezone != "Europe/Kyiv" {
		t.Fatalf("got %+v", s)
	}
}

func TestNewSettings_AllFields(t *testing.T) {
	s, err := domain.NewSettings(domain.CreateInput{Name: "Студія", Currency: ptr("EUR"), Timezone: ptr("Europe/Warsaw")})
	if err != nil {
		t.Fatal(err)
	}
	if s.Currency != "EUR" || s.Timezone != "Europe/Warsaw" {
		t.Fatalf("got %+v", s)
	}
}

func TestNewSettings_Invalid(t *testing.T) {
	cases := map[string]struct {
		in   domain.CreateInput
		want map[string]string
	}{
		"blank name, unknown currency": {
			domain.CreateInput{Name: "   ", Currency: ptr("XYZ")},
			map[string]string{"name": "required", "currency": "unsupported"},
		},
		"name over 100 characters": {
			domain.CreateInput{Name: strings.Repeat("я", 101)},
			map[string]string{"name": "too_long"},
		},
		"unknown timezone": {
			domain.CreateInput{Name: "Студія", Timezone: ptr("Mars/Olympus")},
			map[string]string{"timezone": "invalid"},
		},
		"local is not an IANA zone": {
			domain.CreateInput{Name: "Студія", Timezone: ptr("Local")},
			map[string]string{"timezone": "invalid"},
		},
		"empty timezone": {
			domain.CreateInput{Name: "Студія", Timezone: ptr("")},
			map[string]string{"timezone": "invalid"},
		},
		"lowercase currency": {
			domain.CreateInput{Name: "Студія", Currency: ptr("uah")},
			map[string]string{"currency": "unsupported"},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := domain.NewSettings(tc.in)
			got := fieldsOf(t, err)
			if len(got) != len(tc.want) {
				t.Fatalf("fields = %v, want %v", got, tc.want)
			}
			for f, code := range tc.want {
				if got[f] != code {
					t.Errorf("fields[%s] = %q, want %q (all: %v)", f, got[f], code, got)
				}
			}
		})
	}
}

func TestNameOf100CharactersIsAccepted(t *testing.T) {
	if _, err := domain.NewSettings(domain.CreateInput{Name: strings.Repeat("я", 100)}); err != nil {
		t.Fatal(err)
	}
}

func TestApply_ChangesNameAndTimezoneOnly(t *testing.T) {
	org := domain.Organization{Settings: domain.Settings{Name: "Стара", Currency: "UAH", Timezone: "Europe/Kyiv"}}

	got, err := org.Apply(domain.UpdateInput{Name: ptr("Нова"), Timezone: ptr("Europe/Berlin"), Currency: ptr("UAH")})
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Нова" || got.Timezone != "Europe/Berlin" || got.Currency != "UAH" {
		t.Fatalf("got %+v", got.Settings)
	}

	_, err = org.Apply(domain.UpdateInput{Currency: ptr("USD"), Name: ptr(" ")})
	if f := fieldsOf(t, err); f["currency"] != "immutable" || f["name"] != "required" {
		t.Fatalf("fields = %v", f)
	}
}

func TestLocation(t *testing.T) {
	loc, err := domain.Settings{Timezone: "Europe/Kyiv"}.Location()
	if err != nil || loc.String() != "Europe/Kyiv" {
		t.Fatalf("loc = %v, err = %v", loc, err)
	}
}
