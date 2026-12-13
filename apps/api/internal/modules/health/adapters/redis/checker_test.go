package redis_test

import (
	"context"
	"testing"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/health/adapters/redis"
	"github.com/bostud/zapys/apps/api/internal/modules/health/app"
	"github.com/bostud/zapys/apps/api/internal/modules/health/domain"
	platformredis "github.com/bostud/zapys/apps/api/internal/platform/redis"
	"github.com/bostud/zapys/apps/api/internal/testinfra"
)

func TestChecker_ReportsRealRedisAndOutage(t *testing.T) {
	url, stop := testinfra.Redis(t)
	client, err := platformredis.NewClient(url)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	checker := redis.NewChecker(client)
	if checker.Name() != "redis" {
		t.Fatalf("Name() = %q", checker.Name())
	}
	readiness := app.NewReadiness(time.Second, checker)

	if rep := readiness.Check(context.Background()); rep.Checks["redis"] != domain.StatusOK {
		t.Fatalf("running redis reported %v", rep.Checks)
	}

	stop()
	start := time.Now()
	rep := readiness.Check(context.Background())
	if rep.Checks["redis"] != domain.StatusUnavailable {
		t.Fatalf("stopped redis reported %v", rep.Checks)
	}
	if elapsed := time.Since(start); elapsed >= 2*time.Second {
		t.Fatalf("readiness took %v, must be < 2s", elapsed)
	}
}
