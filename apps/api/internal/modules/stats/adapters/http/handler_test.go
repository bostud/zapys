package http_test

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	statshttp "github.com/bostud/zapys/apps/api/internal/modules/stats/adapters/http"
	"github.com/bostud/zapys/apps/api/internal/modules/stats/app"
)

func get(t *testing.T, records app.Counter) *httptest.ResponseRecorder {
	t.Helper()
	n := func(n int64) app.Counter { return func(context.Context) (int64, error) { return n, nil } }
	mux := http.NewServeMux()
	statshttp.Register(mux, app.NewService(app.Sources{Users: n(3), Organizations: n(2), Records: records}, time.Hour), slog.New(slog.DiscardHandler))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/stats", nil))
	return rec
}

func TestStats_OnlyTheThreeTotals(t *testing.T) {
	rec := get(t, func(context.Context) (int64, error) { return 5, nil })
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"users":3,"organizations":2,"records":5}` {
		t.Fatalf("stats = %d %s", rec.Code, rec.Body)
	}
}

func TestStats_FailureHidesNumbersAndCause(t *testing.T) {
	rec := get(t, func(context.Context) (int64, error) { return 0, errors.New("dial tcp 10.0.0.5:5432: refused") })
	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), `"code":"internal"`) {
		t.Fatalf("stats = %d %s", rec.Code, rec.Body)
	}
	for _, leak := range []string{"users", "5432", "refused"} {
		if strings.Contains(rec.Body.String(), leak) {
			t.Errorf("body contains %q: %s", leak, rec.Body)
		}
	}
}
