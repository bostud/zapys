package domain_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/bostud/zapys/apps/api/internal/modules/services/domain"
)

func fields(t *testing.T, err error) map[string]string {
	t.Helper()
	var ve *domain.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("err = %v, want ValidationError", err)
	}
	out := map[string]string{}
	for _, f := range ve.Fields {
		out[f.Field] = f.Code
	}
	return out
}

func TestDraft_Valid(t *testing.T) {
	d, err := domain.Draft{Name: "  Манікюр ", Price: 60000, Duration: 90}.Validate()
	if err != nil {
		t.Fatal(err)
	}
	if d.Name != "Манікюр" || d.Price != 60000 || d.Duration != 90 {
		t.Fatalf("details = %+v", d)
	}
}

func TestDraft_Invalid(t *testing.T) {
	cases := []struct {
		name  string
		draft domain.Draft
		field string
		code  string
	}{
		{"empty name", domain.Draft{Name: "   ", Duration: 30}, "name", "required"},
		{"long name", domain.Draft{Name: strings.Repeat("я", 101), Duration: 30}, "name", "too_long"},
		{"negative price", domain.Draft{Name: "A", Price: -1, Duration: 30}, "price", "negative"},
		{"duration not a multiple of 5", domain.Draft{Name: "A", Duration: 7}, "durationMinutes", "invalid"},
		{"duration too short", domain.Draft{Name: "A", Duration: 0}, "durationMinutes", "invalid"},
		{"duration too long", domain.Draft{Name: "A", Duration: 725}, "durationMinutes", "invalid"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.draft.Validate()
			if got := fields(t, err)[tc.field]; got != tc.code {
				t.Fatalf("%s = %q, want %q", tc.field, got, tc.code)
			}
		})
	}
}

func TestDraft_LimitsInclusive(t *testing.T) {
	for _, d := range []int{5, 720} {
		if _, err := (domain.Draft{Name: "A", Duration: d}).Validate(); err != nil {
			t.Errorf("duration %d: %v", d, err)
		}
	}
	if _, err := (domain.Draft{Name: strings.Repeat("я", 100), Duration: 5}).Validate(); err != nil {
		t.Errorf("100-rune name: %v", err)
	}
}

func TestNameKey_IgnoresCaseAndEdgeSpaces(t *testing.T) {
	if domain.NameKey(" манікюр ") != domain.NameKey("Манікюр") {
		t.Fatal("keys differ")
	}
	if domain.NameKey("Манікюр") == domain.NameKey("Педикюр") {
		t.Fatal("different names share a key")
	}
}
