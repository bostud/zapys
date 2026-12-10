package http_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	healthhttp "github.com/bostud/zapys/apps/api/internal/modules/health/adapters/http"
	"github.com/bostud/zapys/apps/api/internal/modules/health/domain"
)

type fakeReadiness domain.Report

func (f fakeReadiness) Check(context.Context) domain.Report { return domain.Report(f) }

func serve(t *testing.T, rep domain.Report, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	healthhttp.Register(mux, fakeReadiness(rep))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q", cc)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not JSON: %q", rec.Body.String())
	}
	return body
}

var down = domain.Report{Checks: map[string]domain.Status{"postgres": domain.StatusUnavailable, "redis": domain.StatusUnavailable}}

func TestHealthz_OKEvenWhenDependenciesAreDown(t *testing.T) {
	rec := serve(t, down, http.MethodGet, "/api/healthz")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if body := decode(t, rec); len(body) != 1 || body["status"] != "ok" {
		t.Fatalf(`body = %v, want {"status":"ok"}`, body)
	}
}

func TestReadyz_AllOK(t *testing.T) {
	rep := domain.Report{Checks: map[string]domain.Status{"postgres": domain.StatusOK, "redis": domain.StatusOK}}
	rec := serve(t, rep, http.MethodGet, "/api/readyz")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := decode(t, rec)
	checks, _ := body["checks"].(map[string]any)
	if body["status"] != "ready" || checks["postgres"] != "ok" || checks["redis"] != "ok" {
		t.Fatalf("body = %v", body)
	}
}

func TestReadyz_RedisUnavailable(t *testing.T) {
	rep := domain.Report{Checks: map[string]domain.Status{"postgres": domain.StatusOK, "redis": domain.StatusUnavailable}}
	rec := serve(t, rep, http.MethodGet, "/api/readyz")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d", rec.Code)
	}
	body := decode(t, rec)
	checks, _ := body["checks"].(map[string]any)
	if body["status"] != "not_ready" || checks["postgres"] != "ok" || checks["redis"] != "unavailable" {
		t.Fatalf("body = %v", body)
	}
	// only status strings; no error text, hosts or versions
	if len(body) != 2 || len(checks) != 2 {
		t.Fatalf("unexpected extra fields: %v", body)
	}
}

func TestOnlyGETIsAllowed(t *testing.T) {
	for _, path := range []string{"/api/healthz", "/api/readyz"} {
		if rec := serve(t, down, http.MethodPost, path); rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("POST %s = %d, want 405", path, rec.Code)
		}
	}
}
