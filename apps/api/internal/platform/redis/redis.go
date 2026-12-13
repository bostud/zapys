package redis

import (
	"fmt"

	goredis "github.com/redis/go-redis/v9"
)

// NewClient creates a client from a redis:// or rediss:// URL. It does not
// connect until first use. Errors never include the URL, which carries credentials.
func NewClient(url string) (*goredis.Client, error) {
	opts, err := goredis.ParseURL(url)
	if err != nil {
		return nil, fmt.Errorf("redis: invalid connection URL")
	}
	// Honour context deadlines on every command; readiness checks rely on it.
	opts.ContextTimeoutEnabled = true
	return goredis.NewClient(opts), nil
}
