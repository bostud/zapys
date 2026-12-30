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
	"github.com/bostud/zapys/apps/api/internal/modules/calendar"
	"github.com/bostud/zapys/apps/api/internal/modules/expenses"
	"github.com/bostud/zapys/apps/api/internal/modules/finance"
	"github.com/bostud/zapys/apps/api/internal/modules/health"
	"github.com/bostud/zapys/apps/api/internal/modules/identity"
	"github.com/bostud/zapys/apps/api/internal/modules/organization"
	"github.com/bostud/zapys/apps/api/internal/modules/people"
	"github.com/bostud/zapys/apps/api/internal/modules/sales"
	"github.com/bostud/zapys/apps/api/internal/modules/services"
	"github.com/bostud/zapys/apps/api/internal/modules/stats"
	"github.com/bostud/zapys/apps/api/internal/modules/storage"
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

	return &App{cfg: cfg, log: log, pool: pool, redis: rdb, handler: routes(cfg, log, pool, rdb)}, nil
}

// routes builds the API's HTTP surface:
//   - public: health, sign-in and the portal's totals (user-auth spec,
//     "Захищені ендпоінти API");
//   - everything else under /api/ requires a session, so unknown routes answer
//     401 to anonymous clients and 404 only once signed in;
//   - state-changing requests must come from the portal's own origin (CSRF);
//   - requests of one client address are limited before anything else runs
//     (rate-limiting spec).
func routes(cfg config.Config, log *slog.Logger, pool *pgxpool.Pool, rdb *goredis.Client) http.Handler {
	public := http.NewServeMux()
	health.New(health.Deps{Postgres: pool, Redis: rdb, CheckTimeout: cfg.Health.CheckTimeout}).RegisterHTTP(public)

	id := identity.New(identity.Deps{
		Postgres: pool,
		Redis:    rdb,
		OIDC: identity.OIDC{
			IssuerURL:      cfg.Auth.OIDCIssuerURL,
			BackchannelURL: cfg.Auth.OIDCBackchannelURL,
			ClientID:       cfg.Auth.OIDCClientID,
			ClientSecret:   cfg.Auth.OIDCClientSecret.Reveal(),
		},
		PublicURL:     cfg.Auth.PublicURL,
		SessionTTL:    cfg.Auth.SessionTTL,
		SecureCookies: cfg.Auth.SecureCookies(),
		Log:           log,
	})
	id.RegisterHTTP(public)

	// Modules with user data register their routes here.
	protected := http.NewServeMux()
	org := organization.New(organization.Deps{Postgres: pool, Log: log})
	org.RegisterHTTP(protected)

	// Organization data (people, calendar, services, storage, sales, expenses,
	// finance): every request runs as the user's organization, which only the session decides.
	data := http.NewServeMux()
	protected.Handle("/api/", org.RequireOrganization(data))

	cal := registerData(data, pool, log)
	public.Handle("/api/", id.RequireUser(protected))

	stats.New(stats.Deps{
		Log: log, CacheTTL: cfg.Stats.CacheTTL,
		Users: id.CountUsers, Organizations: org.Count, Records: cal.CountRecords,
	}).RegisterHTTP(public)

	return limitRequests(cfg, log, httpserver.RequireSameOrigin(cfg.Auth.PublicURL, public))
}

// limitRequests puts the rate limits in front of the whole API: one for the
// public totals, one for everything else, none for the health checks.
func limitRequests(cfg config.Config, log *slog.Logger, next http.Handler) http.Handler {
	totals := httpserver.NewLimiter(cfg.RateLimit.StatsPerMinute)
	rest := httpserver.NewLimiter(cfg.RateLimit.PerMinute)
	return httpserver.RateLimit(httpserver.RateLimitOptions{
		LimiterFor: func(r *http.Request) *httpserver.Limiter {
			switch r.URL.Path {
			case "/api/healthz", "/api/readyz":
				return nil
			case "/api/stats":
				return totals
			}
			return rest
		},
		RedirectFor: func(r *http.Request) string {
			switch r.URL.Path {
			case identity.StartPath, identity.RedirectPath:
				return "/sign-in?error=rate_limited"
			}
			return ""
		},
		// The portal is on the internet exactly when it is served over HTTPS.
		Internet: cfg.Auth.SecureCookies(),
		Log:      log,
	}, next)
}

// Handler is the API's root HTTP handler (without the logging middleware the
// server adds).
func (a *App) Handler() http.Handler { return a.handler }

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

// registerData wires the organization data modules to each other (ADR-0003:
// only here) and mounts their endpoints on data. It returns the calendar,
// whose records the portal's totals count.
func registerData(data *http.ServeMux, pool *pgxpool.Pool, log *slog.Logger) *calendar.Module {
	ppl := people.New(people.Deps{Postgres: pool, Log: log})
	ppl.RegisterHTTP(data)
	svcs := services.New(services.Deps{Postgres: pool, Log: log})
	svcs.RegisterHTTP(data)
	cal := calendar.New(calendar.Deps{
		Postgres: pool, Log: log,
		People: calendarPeople{ppl}, Services: calendarServices{svcs},
	})
	cal.RegisterHTTP(data)
	// The calendar is the visit source of people and services.
	ppl.SetActivitySources(peopleVisits{cal: cal, svcs: svcs}, nil)
	svcs.SetUsageSource(servicesUsage{cal})
	stock := storage.New(storage.Deps{Postgres: pool, Log: log})
	stock.RegisterHTTP(data)
	sold := sales.New(sales.Deps{
		Postgres: pool, Log: log,
		People: salesPeople{ppl}, Storage: salesStorage{stock},
	})
	sold.RegisterHTTP(data)
	// Sales are the sales source of people and storage.
	ppl.SetActivitySources(nil, peopleSales{sold})
	stock.SetSalesSource(storageSales{sold})
	spent := expenses.New(expenses.Deps{Postgres: pool, Log: log})
	spent.RegisterHTTP(data)
	finance.New(finance.Deps{
		Log:      log,
		Income:   []finance.IncomeSource{financeVisits{cal}, financeSales{sold}},
		Expenses: financeExpenses{spent},
	}).RegisterHTTP(data)
	return cal
}
