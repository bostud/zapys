package phone_test

import (
	"testing"

	"github.com/bostud/zapys/apps/api/internal/modules/people/adapters/phone"
)

func TestNormalize(t *testing.T) {
	ok := map[string]string{
		"+380 (67) 123-45-67": "+380671234567",
		"+380671234567":       "+380671234567",
		"+48 601 234 567":     "+48601234567",
		"+1 (212) 555-0123":   "+12125550123",
	}
	for in, want := range ok {
		got, valid := phone.Normalize(in)
		if !valid || got != want {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, valid, want)
		}
	}
	for _, in := range []string{"+380 12", "0671234567", "phone", "+999 123 456 789", "+380 67 123 45 67 ext. 5 and more text"} {
		if got, valid := phone.Normalize(in); valid {
			t.Errorf("Normalize(%q) = %q, want invalid", in, got)
		}
	}
}
