package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/health/adapters/postgres"
	"github.com/bostud/zapys/apps/api/internal/modules/health/app"
	"github.com/bostud/zapys/apps/api/internal/modules/health/domain"
	platformpg "github.com/bostud/zapys/apps/api/internal/platform/postgres"
	"github.com/bostud/zapys/apps/api/internal/testinfra"
)

func TestChecker_ReportsRealDatabaseAndOutage(t *testing.T) {
	url, stop := testinfra.Postgres(t)
	pool, err := platformpg.NewPool(context.Background(), url, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	checker := postgres.NewChecker(pool)
	if checker.Name() != "postgres" {
		t.Fatalf("Name() = %q", checker.Name())
	}
	readiness := app.NewReadiness(time.Second, checker)

	if rep := readiness.Check(context.Background()); rep.Checks["postgres"] != domain.StatusOK {
		t.Fatalf("running database reported %v", rep.Checks)
	}

	stop()
	start := time.Now()
	rep := readiness.Check(context.Background())
	if rep.Checks["postgres"] != domain.StatusUnavailable {
		t.Fatalf("stopped database reported %v", rep.Checks)
	}
	if elapsed := time.Since(start); elapsed >= 2*time.Second {
		t.Fatalf("readiness took %v, must be < 2s", elapsed)
	}
}
