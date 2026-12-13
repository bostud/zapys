package redis_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"sync"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/bostud/zapys/apps/api/internal/modules/identity/adapters/redis"
	"github.com/bostud/zapys/apps/api/internal/modules/identity/app"
	"github.com/bostud/zapys/apps/api/internal/modules/identity/domain"
	platformredis "github.com/bostud/zapys/apps/api/internal/platform/redis"
	"github.com/bostud/zapys/apps/api/internal/testinfra"
)

var ctx = context.Background()

func client(t *testing.T) *goredis.Client {
	t.Helper()
	url, _ := testinfra.Redis(t)
	c, err := platformredis.NewClient(url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func TestSessions_StoredUnderHashOfID(t *testing.T) {
	rdb := client(t)
	sessions := redis.NewSessions(rdb)

	sid, err := sessions.Create(ctx, "user-1", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if len(sid) < 43 {
		t.Fatalf("session id too short to be unguessable: %q", sid)
	}
	keys, err := rdb.Keys(ctx, "*").Result()
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(sid))
	want := "identity:session:" + hex.EncodeToString(sum[:])
	if len(keys) != 1 || keys[0] != want {
		t.Fatalf("keys = %v, want [%s]", keys, want)
	}
	for _, k := range keys {
		if strings.Contains(k, sid) {
			t.Fatal("raw session id must not appear in Redis")
		}
	}

	other, _ := sessions.Create(ctx, "user-1", time.Hour)
	if other == sid {
		t.Fatal("session ids must be unique")
	}
}

func TestSessions_TouchExtendsAndExpires(t *testing.T) {
	rdb := client(t)
	sessions := redis.NewSessions(rdb)

	sid, err := sessions.Create(ctx, "user-1", 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	id, ok, err := sessions.Touch(ctx, sid, time.Hour)
	if err != nil || !ok || id != domain.UserID("user-1") {
		t.Fatalf("Touch = %q, %v, %v", id, ok, err)
	}
	sum := sha256.Sum256([]byte(sid))
	ttl, err := rdb.TTL(ctx, "identity:session:"+hex.EncodeToString(sum[:])).Result()
	if err != nil || ttl < 59*time.Minute {
		t.Fatalf("TTL after Touch = %v, %v; want ~1h", ttl, err)
	}

	short, _ := sessions.Create(ctx, "user-2", time.Second)
	time.Sleep(1500 * time.Millisecond)
	if _, ok, err := sessions.Touch(ctx, short, time.Hour); ok || err != nil {
		t.Fatalf("expired session: ok=%v err=%v", ok, err)
	}
}

func TestSessions_DeleteRevokes(t *testing.T) {
	sessions := redis.NewSessions(client(t))
	sid, _ := sessions.Create(ctx, "user-1", time.Hour)

	if err := sessions.Delete(ctx, sid); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := sessions.Touch(ctx, sid, time.Hour); ok || err != nil {
		t.Fatalf("deleted session: ok=%v err=%v", ok, err)
	}
	if err := sessions.Delete(ctx, "unknown"); err != nil {
		t.Fatalf("deleting an unknown session: %v", err)
	}
}

func TestLoginStates_SingleUseAndExpiring(t *testing.T) {
	rdb := client(t)
	states := redis.NewLoginStates(rdb)
	want := app.LoginState{Verifier: "v", Nonce: "n", ReturnTo: "/calendar"}

	if err := states.Save(ctx, "state-1", want, time.Minute); err != nil {
		t.Fatal(err)
	}
	if keys, _ := rdb.Keys(ctx, "identity:login:*").Result(); len(keys) != 1 {
		t.Fatalf("keys = %v, want one identity:login:* key", keys)
	}

	// Two callbacks racing with one state: exactly one wins.
	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		wins int
	)
	for range 5 {
		wg.Go(func() {
			got, ok, err := states.Take(ctx, "state-1")
			if err != nil {
				t.Error(err)
			}
			if ok {
				mu.Lock()
				wins++
				mu.Unlock()
				if got != want {
					t.Errorf("Take = %+v, want %+v", got, want)
				}
			}
		})
	}
	wg.Wait()
	if wins != 1 {
		t.Fatalf("state taken %d times, want 1", wins)
	}

	if _, ok, err := states.Take(ctx, "never-saved"); ok || err != nil {
		t.Fatalf("unknown state: ok=%v err=%v", ok, err)
	}

	_ = states.Save(ctx, "state-2", want, time.Second)
	time.Sleep(1500 * time.Millisecond)
	if _, ok, _ := states.Take(ctx, "state-2"); ok {
		t.Fatal("expired state accepted")
	}
}
