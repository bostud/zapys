// Package health is the public facade of the health module: the only package
// other modules and bootstrap may import (ADR-0003). It exposes liveness and
// readiness of the API and its infrastructure dependencies.
package health

import (
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"

	healthhttp "github.com/bostud/zapys/apps/api/internal/modules/health/adapters/http"
	healthpg "github.com/bostud/zapys/apps/api/internal/modules/health/adapters/postgres"
	healthredis "github.com/bostud/zapys/apps/api/internal/modules/health/adapters/redis"
	"github.com/bostud/zapys/apps/api/internal/modules/health/app"
)

// Deps are the infrastructure handles and settings the module needs.
type Deps struct {
	Postgres     *pgxpool.Pool
	Redis        *goredis.Client
	CheckTimeout time.Duration
}

// Module is the wired health module.
type Module struct {
	readiness *app.Readiness
}

// New wires the module's adapters into its use cases.
func New(d Deps) *Module {
	return &Module{
		readiness: app.NewReadiness(d.CheckTimeout,
			healthpg.NewChecker(d.Postgres),
			healthredis.NewChecker(d.Redis),
		),
	}
}

// RegisterHTTP mounts the module's endpoints.
func (m *Module) RegisterHTTP(mux *http.ServeMux) {
	healthhttp.Register(mux, m.readiness)
}
