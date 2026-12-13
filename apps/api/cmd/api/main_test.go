package main_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/bostud/zapys/apps/api/internal/testinfra"
)

var binary string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "api-bin")
	if err != nil {
		panic(err)
	}
	binary = filepath.Join(dir, "api")
	if out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		panic(string(out))
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

// authEnv holds the required sign-in settings; the provider is never
// contacted by these tests (discovery happens lazily on the first sign-in).
func authEnv() []string {
	return []string{
		"API_PUBLIC_URL=http://localhost:5173",
		"API_OIDC_ISSUER_URL=http://127.0.0.1:1/default",
		"API_OIDC_CLIENT_ID=test-client",
		"API_OIDC_CLIENT_SECRET=test-secret",
	}
}

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func TestServe_InvalidConfigExitsBeforeListening(t *testing.T) {
	port := freePort(t)
	cmd := exec.Command(binary, "serve")
	cmd.Env = []string{
		"API_HTTP_PORT=" + strconv.Itoa(port),
		"API_POSTGRES_URL=mysql://user:TopSecret@db/zapys",
		// API_REDIS_URL intentionally missing
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	select {
	case err := <-done:
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) || exitErr.ExitCode() == 0 {
			t.Fatalf("expected non-zero exit, got %v", err)
		}
	case <-time.After(5 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("process did not exit on invalid configuration")
	}

	if conn, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(port), 200*time.Millisecond); err == nil {
		conn.Close()
		t.Fatal("port was opened despite invalid configuration")
	}
	out := stderr.String()
	for _, v := range []string{"API_POSTGRES_URL", "API_REDIS_URL"} {
		if !strings.Contains(out, v) {
			t.Errorf("stderr does not name %s: %s", v, out)
		}
	}
	if strings.Contains(out, "TopSecret") {
		t.Errorf("stderr leaks secret: %s", out)
	}
}

func TestUnknownCommandExitsWithUsage(t *testing.T) {
	out, err := exec.Command(binary, "bogus").CombinedOutput()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 2 {
		t.Fatalf("expected exit code 2, got %v", err)
	}
	if !strings.Contains(string(out), "usage") {
		t.Errorf("expected usage message, got %s", out)
	}
}

func TestServe_ReadyWithRealDependenciesAndGracefulExit(t *testing.T) {
	pgURL, _ := testinfra.Postgres(t)
	redisURL, _ := testinfra.Redis(t)
	port := freePort(t)

	cmd := exec.Command(binary, "serve")
	cmd.Env = append([]string{
		"API_HTTP_PORT=" + strconv.Itoa(port),
		"API_POSTGRES_URL=" + pgURL,
		"API_REDIS_URL=" + redisURL,
	}, authEnv()...)
	var logs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &logs, &logs
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	t.Cleanup(func() { _ = cmd.Process.Kill() })

	base := "http://127.0.0.1:" + strconv.Itoa(port)
	deadline := time.Now().Add(15 * time.Second)
	for {
		resp, err := http.Get(base + "/api/readyz")
		if err == nil {
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				if !strings.Contains(string(body), `"postgres":"ok"`) || !strings.Contains(string(body), `"redis":"ok"`) {
					t.Fatalf("unexpected body: %s", body)
				}
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("API never became ready; logs:\n%s", logs.String())
		}
		time.Sleep(200 * time.Millisecond)
	}

	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("exit after SIGTERM: %v; logs:\n%s", err, logs.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("API did not exit after SIGTERM")
	}
}

func TestMigrate_AppliesEmbeddedMigrationsIdempotently(t *testing.T) {
	pgURL, _ := testinfra.Postgres(t)
	redisURL, _ := testinfra.Redis(t)
	env := append([]string{"API_POSTGRES_URL=" + pgURL, "API_REDIS_URL=" + redisURL}, authEnv()...)

	for run := 1; run <= 2; run++ {
		cmd := exec.Command(binary, "migrate")
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("migrate run %d: %v\n%s", run, err, out)
		}
	}

	conn, err := pgx.Connect(context.Background(), pgURL)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())

	var applied int
	if err := conn.QueryRow(context.Background(),
		"SELECT count(*) FROM goose_db_version WHERE version_id > 0 AND is_applied").Scan(&applied); err != nil {
		t.Fatalf("goose version table: %v", err)
	}
	var rows int
	if err := conn.QueryRow(context.Background(),
		"SELECT count(*) FROM goose_db_version WHERE version_id > 0").Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if applied == 0 || rows != applied {
		t.Fatalf("applied=%d rows=%d: second run must not re-apply migrations", applied, rows)
	}

	// 6.2: the health module owns its schema (ADR-0003).
	var exists bool
	if err := conn.QueryRow(context.Background(),
		"SELECT EXISTS (SELECT 1 FROM information_schema.schemata WHERE schema_name = 'health')").Scan(&exists); err != nil || !exists {
		t.Fatalf("schema health missing (err=%v)", err)
	}
}

func TestMigrate_FailsWhenDatabaseIsDown(t *testing.T) {
	cmd := exec.Command(binary, "migrate")
	cmd.Env = append([]string{
		"API_POSTGRES_URL=postgres://u:p@127.0.0.1:1/db?sslmode=disable&connect_timeout=2",
		"API_REDIS_URL=redis://127.0.0.1:1/0",
	}, authEnv()...)
	if out, err := cmd.CombinedOutput(); err == nil {
		t.Fatalf("migrate must fail without a database; output:\n%s", out)
	}
}

func TestHealthcheck_ReflectsLiveness(t *testing.T) {
	port := freePort(t)
	env := append([]string{
		"API_HTTP_PORT=" + strconv.Itoa(port),
		"API_POSTGRES_URL=postgres://u:p@127.0.0.1:1/db",
		"API_REDIS_URL=redis://127.0.0.1:1/0",
	}, authEnv()...)
	check := func() error {
		cmd := exec.Command(binary, "healthcheck")
		cmd.Env = env
		return cmd.Run()
	}

	if err := check(); err == nil {
		t.Fatal("healthcheck must fail when nothing listens")
	}

	srv := exec.Command(binary, "serve")
	srv.Env = env
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Process.Kill(); _ = srv.Wait() })

	deadline := time.Now().Add(10 * time.Second)
	for check() != nil {
		if time.Now().After(deadline) {
			t.Fatal("healthcheck never succeeded against a live server")
		}
		time.Sleep(100 * time.Millisecond)
	}
}
