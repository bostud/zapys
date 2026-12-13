package testinfra

import (
	"crypto/rand"
	"fmt"
	"testing"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/organization"
)

// TwoOrganizations returns two distinct organizations (random ids, Kyiv time)
// for "data of A is invisible from B" checks that every data module has
// (organization-data-access spec). Put one in a context with
// organization.WithOrg, or pass its ID to a repository.
func TwoOrganizations(t testing.TB) (a, b organization.Organization) {
	t.Helper()
	kyiv, err := time.LoadLocation("Europe/Kyiv")
	if err != nil {
		t.Fatal(err)
	}
	a = organization.Organization{ID: NewUUID(), Currency: "UAH", Location: kyiv}
	b = organization.Organization{ID: NewUUID(), Currency: "UAH", Location: kyiv}
	return a, b
}

// NewUUID returns a random (version 4) UUID string.
func NewUUID() string {
	var u [16]byte
	_, _ = rand.Read(u[:])
	u[6] = u[6]&0x0f | 0x40
	u[8] = u[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", u[0:4], u[4:6], u[6:8], u[8:10], u[10:])
}
