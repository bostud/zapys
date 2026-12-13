package redis

import (
	"context"

	goredis "github.com/redis/go-redis/v9"

	"github.com/bostud/zapys/apps/api/internal/modules/health/app"
)

type checker struct{ client *goredis.Client }

// NewChecker returns the readiness port implementation for Redis.
func NewChecker(client *goredis.Client) app.DependencyChecker { return checker{client} }

func (checker) Name() string                      { return "redis" }
func (c checker) Check(ctx context.Context) error { return c.client.Ping(ctx).Err() }
