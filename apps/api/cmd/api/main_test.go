package main_test

import (
	"bytes"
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
	cmd.Env = []string{
		"API_HTTP_PORT=" + strconv.Itoa(port),
		"API_POSTGRES_URL=" + pgURL,
		"API_REDIS_URL=" + redisURL,
	}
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
