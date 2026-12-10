package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bostud/zapys/apps/api/internal/modules/health/app"
)

type checker struct{ pool *pgxpool.Pool }

// NewChecker returns the readiness port implementation for PostgreSQL.
func NewChecker(pool *pgxpool.Pool) app.DependencyChecker { return checker{pool} }

func (checker) Name() string                      { return "postgres" }
func (c checker) Check(ctx context.Context) error { return c.pool.Ping(ctx) }
