package archtest_test

import (
	"strings"
	"testing"

	"github.com/bostud/zapys/apps/api/internal/archtest"
)

const mod = "github.com/bostud/zapys/apps/api"

func p(rel string) string { return mod + "/" + rel }

func TestCheck_Rules(t *testing.T) {
	cases := []struct {
		name     string
		from, to string
		// substrings the violation message must contain; empty = allowed
		want []string
	}{
		// allowed
		{"domain imports stdlib", "internal/modules/billing/domain", "time", nil},
		{"app imports own domain", "internal/modules/billing/app", "internal/modules/billing/domain", nil},
		{"adapter imports own app", "internal/modules/billing/adapters/http", "internal/modules/billing/app", nil},
		{"adapter imports platform", "internal/modules/billing/adapters/postgres", "internal/platform/postgres", nil},
		{"facade imports own adapters", "internal/modules/billing", "internal/modules/billing/adapters/http", nil},
		{"module imports other facade", "internal/modules/billing/app", "internal/modules/health", nil},
		{"bootstrap imports facade", "internal/bootstrap", "internal/modules/billing", nil},
		{"bootstrap imports config", "internal/bootstrap", "internal/config", nil},
		{"cmd imports bootstrap", "cmd/api", "internal/bootstrap", nil},

		// ADR-0003: cross-module access only through the facade
		{"module imports other module internals", "internal/modules/billing/app", "internal/modules/health/domain",
			[]string{`"billing"`, `"health"`, "facade"}},
		{"bootstrap imports module internals", "internal/bootstrap", "internal/modules/health/adapters/http",
			[]string{`"health"`, "facade"}},
		// ADR-0002: layering inside a module
		{"domain imports third-party", "internal/modules/billing/domain", "github.com/jackc/pgx/v5",
			[]string{"domain", "standard library"}},
		{"domain imports own app", "internal/modules/billing/domain", "internal/modules/billing/app",
			[]string{"domain"}},
		{"app imports own adapter", "internal/modules/billing/app", "internal/modules/billing/adapters/postgres",
			[]string{"app", "adapters"}},
		{"app imports platform", "internal/modules/billing/app", "internal/platform/redis",
			[]string{"app", "platform"}},
		{"platform imports module", "internal/platform/httpserver", "internal/modules/billing",
			[]string{"platform"}},
		// ADR-0004: configuration flows only through bootstrap
		{"module imports config", "internal/modules/billing", "internal/config",
			[]string{"config", "bootstrap"}},
		{"platform imports config", "internal/platform/postgres", "internal/config",
			[]string{"config"}},
		{"module imports bootstrap", "internal/modules/billing", "internal/bootstrap",
			[]string{"bootstrap"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			to := tc.to
			if strings.HasPrefix(to, "internal/") || strings.HasPrefix(to, "cmd/") {
				to = p(to)
			}
			got := archtest.Check(mod, archtest.Graph{p(tc.from): {to}})
			if len(tc.want) == 0 {
				if len(got) != 0 {
					t.Fatalf("unexpected violations: %v", got)
				}
				return
			}
			if len(got) != 1 {
				t.Fatalf("want 1 violation, got %v", got)
			}
			for _, s := range tc.want {
				if !strings.Contains(got[0].Error(), s) {
					t.Errorf("message %q missing %q", got[0].Error(), s)
				}
			}
		})
	}
}

// The real code base must respect every boundary rule.
func TestRepository_RespectsBoundaries(t *testing.T) {
	g, err := archtest.Load("../..")
	if err != nil {
		t.Fatal(err)
	}
	if len(g) < 5 {
		t.Fatalf("loaded only %d packages; loader is broken", len(g))
	}
	for _, v := range archtest.Check(mod, g) {
		t.Error(v)
	}
}
