package domain_test

import (
	"testing"

	"github.com/bostud/zapys/apps/api/internal/modules/health/domain"
)

func TestReport_ReadyOnlyWhenEveryCheckIsOK(t *testing.T) {
	ok := domain.Report{Checks: map[string]domain.Status{"postgres": domain.StatusOK, "redis": domain.StatusOK}}
	if !ok.Ready() {
		t.Error("all ok must be ready")
	}
	down := domain.Report{Checks: map[string]domain.Status{"postgres": domain.StatusOK, "redis": domain.StatusUnavailable}}
	if down.Ready() {
		t.Error("one unavailable must not be ready")
	}
	if (domain.Report{}).Ready() {
		t.Error("a report without checks must not be ready")
	}
}
