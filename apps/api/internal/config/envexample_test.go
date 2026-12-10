package config_test

import (
	"bufio"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/bostud/zapys/apps/api/internal/config"
)

// The repository's .env.example must document exactly the API_* variables
// that config.Load reads (app-configuration spec: documented variable list).
func TestEnvExample_MatchesConfigVariables(t *testing.T) {
	f, err := os.Open("../../../../.env.example")
	if err != nil {
		t.Fatalf("open .env.example: %v", err)
	}
	defer f.Close()

	var documented []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		key, _, ok := strings.Cut(line, "=")
		if !ok || strings.HasPrefix(line, "#") || !strings.HasPrefix(key, "API_") {
			continue
		}
		documented = append(documented, key)
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}

	want := config.Variables()
	slices.Sort(want)
	slices.Sort(documented)
	if !slices.Equal(documented, want) {
		t.Fatalf(".env.example API_* keys = %v\nconfig.Variables()      = %v", documented, want)
	}
}
