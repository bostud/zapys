// Package bootstrap is the composition root: the only place that reads the
// full configuration, creates platform services and wires modules (ADR-0002).
package bootstrap

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"

	"github.com/bostud/zapys/apps/api/internal/config"
	"github.com/bostud/zapys/apps/api/internal/modules/health"
	"github.com/bostud/zapys/apps/api/internal/platform/httpserver"
	"github.com/bostud/zapys/apps/api/internal/platform/postgres"
	"github.com/bostud/zapys/apps/api/internal/platform/redis"
	"github.com/bostud/zapys/apps/api/migrations"
)

// App is the fully wired API.
type App struct {
	cfg     config.Config
	log     *slog.Logger
	pool    *pgxpool.Pool
	redis   *goredis.Client
	handler http.Handler
}

// New creates platform services and modules. Connections are lazy, so New
// succeeds even when PostgreSQL or Redis is down; readiness reports it.
func New(ctx context.Context, cfg config.Config, log *slog.Logger) (*App, error) {
	pool, err := postgres.NewPool(ctx, cfg.Postgres.URL.Reveal(), cfg.Postgres.MaxConns)
	if err != nil {
		return nil, err
	}
	rdb, err := redis.NewClient(cfg.Redis.URL.Reveal())
	if err != nil {
		pool.Close()
		return nil, err
	}

	mux := http.NewServeMux()
	health.New(health.Deps{Postgres: pool, Redis: rdb, CheckTimeout: cfg.Health.CheckTimeout}).RegisterHTTP(mux)

	return &App{cfg: cfg, log: log, pool: pool, redis: rdb, handler: mux}, nil
}

// Serve runs the HTTP server until ctx is cancelled, then shuts down gracefully.
func (a *App) Serve(ctx context.Context) error {
	srv := httpserver.New(a.handler, a.log, a.cfg.HTTP.ShutdownTimeout)
	return srv.ListenAndServe(ctx, net.JoinHostPort("", strconv.Itoa(a.cfg.HTTP.Port)))
}

// Close releases database and cache connections.
func (a *App) Close() {
	a.pool.Close()
	if err := a.redis.Close(); err != nil {
		a.log.Warn("close redis", "error", err.Error())
	}
}

// Migrate applies all pending database migrations.
func Migrate(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	return postgres.Migrate(ctx, cfg.Postgres.URL.Reveal(), migrations.FS, log)
}
