package app

import (
	"context"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/health/domain"
)

// DependencyChecker is the outbound port for one infrastructure dependency.
type DependencyChecker interface {
	Name() string
	Check(ctx context.Context) error
}

// Readiness checks all dependencies in parallel, each bounded by timeout.
type Readiness struct {
	timeout  time.Duration
	checkers []DependencyChecker
}

func NewReadiness(timeout time.Duration, checkers ...DependencyChecker) *Readiness {
	return &Readiness{timeout: timeout, checkers: checkers}
}

type result struct {
	name   string
	status domain.Status
}

// Check never takes longer than the timeout, even if a checker ignores its context.
func (r *Readiness) Check(ctx context.Context) domain.Report {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	results := make(chan result, len(r.checkers))
	for _, c := range r.checkers {
		go func() {
			status := domain.StatusOK
			if err := c.Check(ctx); err != nil {
				status = domain.StatusUnavailable
			}
			results <- result{c.Name(), status}
		}()
	}

	report := domain.Report{Checks: make(map[string]domain.Status, len(r.checkers))}
	for _, c := range r.checkers {
		report.Checks[c.Name()] = domain.StatusUnavailable
	}
	for range r.checkers {
		select {
		case res := <-results:
			report.Checks[res.name] = res.status
		case <-ctx.Done():
			return report // checkers still running are reported unavailable
		}
	}
	return report
}

// ReadinessQuery is the inbound port used by driving adapters (HTTP).
type ReadinessQuery interface {
	Check(ctx context.Context) domain.Report
}

var _ ReadinessQuery = (*Readiness)(nil)
