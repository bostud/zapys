package postgres_test

import (
	"testing"

	"github.com/bostud/zapys/apps/api/internal/platform/postgres"
)

func TestIsUUID(t *testing.T) {
	for s, want := range map[string]bool{
		"7085a2d2-5b60-47cb-9adc-27c2b9076de2": true,
		"7085A2D2-5B60-47CB-9ADC-27C2B9076DE2": true,
		"7085a2d2-5b60-47cb-9adc-27c2b9076de":  false,
		"7085a2d2x5b60-47cb-9adc-27c2b9076de2": false,
		"7085a2d2-5b60-47cb-9adc-27c2b9076dg2": false,
		"":                                     false,
	} {
		if postgres.IsUUID(s) != want {
			t.Errorf("IsUUID(%q) != %v", s, want)
		}
	}
	if got := postgres.UUIDs([]string{"bad", "7085a2d2-5b60-47cb-9adc-27c2b9076de2"}); len(got) != 1 {
		t.Errorf("UUIDs = %v", got)
	}
}
