package logger_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"github.com/bostud/zapys/apps/api/internal/config"
	"github.com/bostud/zapys/apps/api/internal/platform/logger"
)

func TestNew_WritesJSONAtConfiguredLevel(t *testing.T) {
	var buf bytes.Buffer
	log := logger.New(&buf, slog.LevelWarn)
	log.Info("hidden")
	log.Warn("shown", "k", "v")

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 1 {
		t.Fatalf("expected 1 line, got %d: %q", len(lines), buf.String())
	}
	var rec map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &rec); err != nil {
		t.Fatalf("not JSON: %v", err)
	}
	if rec["msg"] != "shown" || rec["k"] != "v" || rec["level"] != "WARN" {
		t.Fatalf("unexpected record: %v", rec)
	}
}

func TestNew_NeverLogsSecretValues(t *testing.T) {
	cfg, err := config.Load(func(k string) (string, bool) {
		return map[string]string{
			"API_POSTGRES_URL": "postgres://u:pg-secret@db/zapys",
			"API_REDIS_URL":    "redis://:redis-secret@cache:6379/0",
		}[k], k == "API_POSTGRES_URL" || k == "API_REDIS_URL"
	})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	log := logger.New(&buf, slog.LevelDebug)
	log.Info("config loaded", "config", cfg, "pg", cfg.Postgres.URL, "redis", cfg.Redis)

	if out := buf.String(); strings.Contains(out, "pg-secret") || strings.Contains(out, "redis-secret") {
		t.Fatalf("secret leaked: %s", out)
	}
}
