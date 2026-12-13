package redis_test

import (
	"context"
	"testing"
	"time"

	"github.com/bostud/zapys/apps/api/internal/platform/redis"
	"github.com/bostud/zapys/apps/api/internal/testinfra"
)

func TestNewClient_ConnectsToRealRedis(t *testing.T) {
	url, _ := testinfra.Redis(t)
	client, err := redis.NewClient(url)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if err := client.Ping(context.Background()).Err(); err != nil {
		t.Fatal(err)
	}
}

func TestNewClient_RejectsMalformedURL(t *testing.T) {
	if _, err := redis.NewClient("not a url"); err == nil {
		t.Fatal("expected error")
	}
}

func TestPing_RespectsTimeoutOnHangingServer(t *testing.T) {
	client, err := redis.NewClient("redis://" + testinfra.HangingServer(t) + "/0")
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	if err := client.Ping(ctx).Err(); err == nil {
		t.Fatal("expected ping error from hanging server")
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("ping took %v, want ~300ms", elapsed)
	}
}
