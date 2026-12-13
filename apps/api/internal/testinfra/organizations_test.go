package testinfra_test

import (
	"regexp"
	"testing"

	"github.com/bostud/zapys/apps/api/internal/testinfra"
)

func TestTwoOrganizations(t *testing.T) {
	a, b := testinfra.TwoOrganizations(t)
	uuid := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	if a.ID == b.ID || !uuid.MatchString(a.ID) || !uuid.MatchString(b.ID) {
		t.Fatalf("ids %q, %q", a.ID, b.ID)
	}
	if a.Location == nil || a.Currency != "UAH" {
		t.Fatalf("a = %+v", a)
	}
}
