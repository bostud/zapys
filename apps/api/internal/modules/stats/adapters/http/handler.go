// Package http exposes the portal's public totals (portal-stats spec):
//
//	GET /api/stats    users, organizations and calendar records of the portal
//
// The endpoint needs no session, so its body carries the three totals only.
package http

import (
	"log/slog"
	"net/http"

	"github.com/bostud/zapys/apps/api/internal/modules/stats/app"
	"github.com/bostud/zapys/apps/api/internal/platform/httpjson"
)

type countsJSON struct {
	Users         int64 `json:"users"`
	Organizations int64 `json:"organizations"`
	Records       int64 `json:"records"`
}

// Register mounts the endpoint on the public routes.
func Register(mux *http.ServeMux, svc *app.Service, log *slog.Logger) {
	mux.HandleFunc("GET /api/stats", func(w http.ResponseWriter, r *http.Request) {
		c, err := svc.Counts(r.Context())
		if err != nil {
			log.ErrorContext(r.Context(), "portal stats failed", "error", err.Error())
			httpjson.WriteInternal(w)
			return
		}
		httpjson.WriteJSON(w, http.StatusOK, countsJSON(c))
	})
}
