package http

import (
	"encoding/json"
	"net/http"

	"github.com/bostud/zapys/apps/api/internal/modules/health/app"
	"github.com/bostud/zapys/apps/api/internal/modules/health/domain"
)

// Register mounts GET /api/healthz (liveness) and GET /api/readyz (readiness).
func Register(mux *http.ServeMux, readiness app.ReadinessQuery) {
	mux.HandleFunc("GET /api/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/readyz", func(w http.ResponseWriter, r *http.Request) {
		report := readiness.Check(r.Context())
		status, code := "ready", http.StatusOK
		if !report.Ready() {
			status, code = "not_ready", http.StatusServiceUnavailable
		}
		writeJSON(w, code, readyBody{Status: status, Checks: report.Checks})
	})
}

type readyBody struct {
	Status string                   `json:"status"`
	Checks map[string]domain.Status `json:"checks"`
}

func writeJSON(w http.ResponseWriter, code int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(body)
}
