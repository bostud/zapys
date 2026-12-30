package bootstrap_test

import (
	"net/http"
	"testing"

	"github.com/bostud/zapys/apps/api/internal/testinfra"
)

// Dependencies are down on purpose: a limited request must not need them.
func newLimitedApp(t *testing.T, env map[string]string) http.Handler {
	t.Helper()
	return newAppWithEnv(t, "postgres://u:p@127.0.0.1:1/db?sslmode=disable", "redis://127.0.0.1:1/0",
		testinfra.NewOIDCProvider(t), false, discard, env)
}

func expect(t *testing.T, h http.Handler, target string, status int) response {
	t.Helper()
	res := do(h, "GET", target, "")
	if res.StatusCode != status {
		t.Fatalf("GET %s = %d %s, want %d", target, res.StatusCode, res.Body, status)
	}
	return res
}

func TestRateLimit_StatsHaveTheirOwnDefaultOf60(t *testing.T) {
	h := newLimitedApp(t, nil)
	for range 60 {
		expect(t, h, "/api/stats", http.StatusInternalServerError)
	}
	expect(t, h, "/api/stats", http.StatusTooManyRequests)
	expect(t, h, "/api/people", http.StatusUnauthorized) // the rest is unaffected
}

func TestRateLimit_RestOfTheAPI(t *testing.T) {
	h := newLimitedApp(t, map[string]string{"API_RATE_LIMIT_PER_MINUTE": "3"})
	for range 3 {
		expect(t, h, "/api/people", http.StatusUnauthorized)
	}
	expect(t, h, "/api/people", http.StatusTooManyRequests)
	expect(t, h, "/api/me", http.StatusTooManyRequests)
	expect(t, h, "/api/does-not-exist", http.StatusTooManyRequests)
	if res := do(h, "POST", "/api/sales", publicURL); res.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("POST = %d", res.StatusCode)
	}
	for _, page := range []string{"/api/auth/google/start", "/api/auth/google/callback?state=x&code=y"} {
		if to := expect(t, h, page, http.StatusFound).Header.Get("Location"); to != "/sign-in?error=rate_limited" {
			t.Fatalf("GET %s leads to %s", page, to)
		}
	}
	expect(t, h, "/api/stats", http.StatusInternalServerError)
	for range 5 {
		expect(t, h, "/api/healthz", http.StatusOK)
		expect(t, h, "/api/readyz", http.StatusServiceUnavailable)
	}
}
