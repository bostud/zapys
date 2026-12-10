// Package testinfra starts real infrastructure for integration tests. It is
// imported only from _test.go files and never compiled into the binary.
package testinfra

import (
	"context"
	"net"
	"sync"
	"testing"

	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"
)

// Images match the production major versions (deploy/compose.yaml).
const (
	PostgresImage = "postgres:18-alpine"
	RedisImage    = "redis:8-alpine"
)

// Postgres starts a PostgreSQL container for the test and returns its URL and
// a function that stops the container (to simulate an outage).
func Postgres(t testing.TB) (url string, stop func()) {
	t.Helper()
	skipIfShort(t)
	ctx := context.Background()
	c, err := tcpostgres.Run(ctx, PostgresImage,
		tcpostgres.WithDatabase("zapys"),
		tcpostgres.WithUsername("zapys"),
		tcpostgres.WithPassword("zapys"),
		tcpostgres.BasicWaitStrategies(),
	)
	testcontainers.CleanupContainer(t, c)
	if err != nil {
		t.Fatalf("start postgres: %v", err)
	}
	url, err = c.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	return url, stopper(t, c)
}

// Redis starts a Redis container for the test and returns its URL and a stop function.
func Redis(t testing.TB) (url string, stop func()) {
	t.Helper()
	skipIfShort(t)
	ctx := context.Background()
	c, err := tcredis.Run(ctx, RedisImage)
	testcontainers.CleanupContainer(t, c)
	if err != nil {
		t.Fatalf("start redis: %v", err)
	}
	url, err = c.ConnectionString(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return url, stopper(t, c)
}

func stopper(t testing.TB, c testcontainers.Container) func() {
	return func() {
		t.Helper()
		if err := c.Stop(context.Background(), nil); err != nil {
			t.Fatalf("stop container: %v", err)
		}
	}
}

// HangingServer returns the address of a TCP server that accepts connections
// and never responds, simulating a dependency that is up but stuck.
func HangingServer(t testing.TB) string {
	t.Helper()
	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var (
		mu    sync.Mutex
		conns []net.Conn
	)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			conns = append(conns, c)
			mu.Unlock()
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		mu.Lock()
		defer mu.Unlock()
		for _, c := range conns {
			_ = c.Close()
		}
	})
	return ln.Addr().String()
}

func skipIfShort(t testing.TB) {
	t.Helper()
	if testing.Short() {
		t.Skip("integration test: needs Docker (run without -short)")
	}
}
