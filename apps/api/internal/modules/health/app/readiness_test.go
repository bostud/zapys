package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/health/app"
	"github.com/bostud/zapys/apps/api/internal/modules/health/domain"
)

type fakeChecker struct {
	name string
	fn   func(ctx context.Context) error
}

func (f fakeChecker) Name() string                    { return f.name }
func (f fakeChecker) Check(ctx context.Context) error { return f.fn(ctx) }

func ok(name string) fakeChecker {
	return fakeChecker{name, func(context.Context) error { return nil }}
}

func failing(name string) fakeChecker {
	return fakeChecker{name, func(context.Context) error { return errors.New("auth failed for user zapys") }}
}

// stuck ignores its context entirely, like a driver that never returns.
func stuck(name string, release <-chan struct{}) fakeChecker {
	return fakeChecker{name, func(context.Context) error { <-release; return nil }}
}

func TestReadiness_AllDependenciesOK(t *testing.T) {
	r := app.NewReadiness(time.Second, ok("postgres"), ok("redis"))
	rep := r.Check(context.Background())
	if !rep.Ready() || rep.Checks["postgres"] != domain.StatusOK || rep.Checks["redis"] != domain.StatusOK {
		t.Fatalf("unexpected report: %+v", rep)
	}
}

func TestReadiness_OneDependencyUnavailable(t *testing.T) {
	r := app.NewReadiness(time.Second, ok("postgres"), failing("redis"))
	rep := r.Check(context.Background())
	if rep.Ready() {
		t.Fatal("must not be ready")
	}
	if rep.Checks["redis"] != domain.StatusUnavailable || rep.Checks["postgres"] != domain.StatusOK {
		t.Fatalf("unexpected report: %+v", rep)
	}
}

func TestReadiness_StuckCheckTimesOut(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	r := app.NewReadiness(50*time.Millisecond, ok("postgres"), stuck("redis", release))

	start := time.Now()
	rep := r.Check(context.Background())
	if elapsed := time.Since(start); elapsed > 300*time.Millisecond {
		t.Fatalf("check took %v, want ~50ms", elapsed)
	}
	if rep.Checks["redis"] != domain.StatusUnavailable || rep.Ready() {
		t.Fatalf("unexpected report: %+v", rep)
	}
}

func TestReadiness_ChecksRunInParallel(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	r := app.NewReadiness(100*time.Millisecond, stuck("postgres", release), stuck("redis", release))

	start := time.Now()
	_ = r.Check(context.Background())
	if elapsed := time.Since(start); elapsed > 180*time.Millisecond {
		t.Fatalf("checks look sequential: took %v", elapsed)
	}
}
