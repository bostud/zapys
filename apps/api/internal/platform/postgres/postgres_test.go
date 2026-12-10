package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/bostud/zapys/apps/api/internal/platform/postgres"
	"github.com/bostud/zapys/apps/api/internal/testinfra"
)

func TestNewPool_ConnectsToRealDatabase(t *testing.T) {
	url, _ := testinfra.Postgres(t)
	pool, err := postgres.NewPool(context.Background(), url, 5)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	var one int
	if err := pool.QueryRow(context.Background(), "SELECT 1").Scan(&one); err != nil || one != 1 {
		t.Fatalf("SELECT 1 = %d, %v", one, err)
	}
	if got := pool.Config().MaxConns; got != 5 {
		t.Fatalf("MaxConns = %d, want 5", got)
	}
}

func TestNewPool_DoesNotFailWhenDatabaseIsDown(t *testing.T) {
	// The API must start and report not-ready rather than crash (service-health spec).
	pool, err := postgres.NewPool(context.Background(), "postgres://u:p@127.0.0.1:1/db", 5)
	if err != nil {
		t.Fatalf("NewPool should be lazy, got %v", err)
	}
	pool.Close()
}

func TestPing_RespectsTimeoutOnHangingServer(t *testing.T) {
	addr := testinfra.HangingServer(t)
	pool, err := postgres.NewPool(context.Background(), "postgres://u:p@"+addr+"/db?sslmode=disable", 1)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	if err := pool.Ping(ctx); err == nil {
		t.Fatal("expected ping error from hanging server")
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("ping took %v, want ~300ms", elapsed)
	}
}
