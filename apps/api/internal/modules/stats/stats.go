// Package stats is the public facade of the stats module (ADR-0003): the
// totals of the whole portal that anyone may see (portal-stats spec). It
// stores nothing and counts through the other modules' facades.
package stats

import (
	"log/slog"
	"net/http"
	"time"

	statshttp "github.com/bostud/zapys/apps/api/internal/modules/stats/adapters/http"
	"github.com/bostud/zapys/apps/api/internal/modules/stats/app"
)

// Counter counts one kind of thing across the whole portal.
type Counter = app.Counter

// Deps are the modules' counters and how long to keep what they counted.
type Deps struct {
	Log                           *slog.Logger
	Users, Organizations, Records Counter
	CacheTTL                      time.Duration
}

// Module is the wired stats module.
type Module struct {
	svc *app.Service
	log *slog.Logger
}

func New(d Deps) *Module {
	src := app.Sources{Users: d.Users, Organizations: d.Organizations, Records: d.Records}
	return &Module{svc: app.NewService(src, d.CacheTTL), log: d.Log}
}

// RegisterHTTP mounts GET /api/stats; it needs no session.
func (m *Module) RegisterHTTP(mux *http.ServeMux) { statshttp.Register(mux, m.svc, m.log) }
