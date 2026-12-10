package config_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bostud/zapys/apps/api/internal/config"
)

func lookupFrom(env map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := env[k]
		return v, ok
	}
}

func validEnv() map[string]string {
	return map[string]string{
		"API_POSTGRES_URL": "postgres://zapys:pg-pass@localhost:5432/zapys?sslmode=disable",
		"API_REDIS_URL":    "redis://:redis-pass@localhost:6379/0",
	}
}

func TestLoad_ValidEnvAppliesDefaults(t *testing.T) {
	cfg, err := config.Load(lookupFrom(validEnv()))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := config.Config{
		HTTP:     config.HTTP{Port: 8000, ShutdownTimeout: 15 * time.Second},
		Postgres: config.Postgres{URL: config.Secret(validEnv()["API_POSTGRES_URL"]), MaxConns: 10},
		Redis:    config.Redis{URL: config.Secret(validEnv()["API_REDIS_URL"])},
		Health:   config.Health{CheckTimeout: time.Second},
		Log:      config.Log{Level: slog.LevelInfo},
	}
	if cfg != want {
		t.Fatalf("config mismatch\n got: %#v\nwant: %#v", cfg, want)
	}
}

func TestLoad_ExplicitValues(t *testing.T) {
	env := validEnv()
	env["API_HTTP_PORT"] = "9090"
	env["API_HTTP_SHUTDOWN_TIMEOUT"] = "5s"
	env["API_POSTGRES_MAX_CONNS"] = "25"
	env["API_HEALTH_CHECK_TIMEOUT"] = "500ms"
	env["API_LOG_LEVEL"] = "debug"

	cfg, err := config.Load(lookupFrom(env))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.HTTP.Port != 9090 || cfg.HTTP.ShutdownTimeout != 5*time.Second ||
		cfg.Postgres.MaxConns != 25 || cfg.Health.CheckTimeout != 500*time.Millisecond ||
		cfg.Log.Level != slog.LevelDebug {
		t.Fatalf("explicit values not applied: %#v", cfg)
	}
}

func TestLoad_MissingRequiredVariable(t *testing.T) {
	env := validEnv()
	delete(env, "API_POSTGRES_URL")

	_, err := config.Load(lookupFrom(env))
	assertInvalidVars(t, err, "API_POSTGRES_URL")
}

func TestLoad_InvalidValues(t *testing.T) {
	cases := map[string]string{
		"API_HTTP_PORT":             "abc",
		"API_HTTP_SHUTDOWN_TIMEOUT": "soon",
		"API_POSTGRES_MAX_CONNS":    "0",
		"API_HEALTH_CHECK_TIMEOUT":  "3s", // readiness must answer within 2s
		"API_LOG_LEVEL":             "loud",
		"API_REDIS_URL":             "http://localhost:6379",
	}
	for name, value := range cases {
		t.Run(name, func(t *testing.T) {
			env := validEnv()
			env[name] = value
			_, err := config.Load(lookupFrom(env))
			assertInvalidVars(t, err, name)
		})
	}
}

func TestLoad_ReportsAllErrorsAtOnce(t *testing.T) {
	env := map[string]string{"API_HTTP_PORT": "70000"}

	_, err := config.Load(lookupFrom(env))
	assertInvalidVars(t, err, "API_HTTP_PORT", "API_POSTGRES_URL", "API_REDIS_URL")
}

func TestLoad_ErrorNeverContainsSecretValue(t *testing.T) {
	env := validEnv()
	env["API_POSTGRES_URL"] = "mysql://zapys:S3cretPass@db:3306/zapys"

	_, err := config.Load(lookupFrom(env))
	assertInvalidVars(t, err, "API_POSTGRES_URL")
	if strings.Contains(err.Error(), "S3cretPass") {
		t.Fatalf("error leaks secret value: %q", err)
	}
}

func TestSecret_NeverRendered(t *testing.T) {
	cfg, err := config.Load(lookupFrom(validEnv()))
	if err != nil {
		t.Fatal(err)
	}
	var logBuf bytes.Buffer
	slog.New(slog.NewJSONHandler(&logBuf, nil)).Info("config", "postgres_url", cfg.Postgres.URL, "cfg", cfg)
	jsonOut, _ := json.Marshal(cfg)

	outputs := map[string]string{
		"%v":   fmt.Sprintf("%v", cfg),
		"%+v":  fmt.Sprintf("%+v", cfg),
		"%#v":  fmt.Sprintf("%#v", cfg),
		"%s":   fmt.Sprintf("%s", cfg.Redis.URL), //nolint:staticcheck // the %s verb itself is under test
		"json": string(jsonOut),
		"slog": logBuf.String(),
	}
	for format, out := range outputs {
		if strings.Contains(out, "pg-pass") || strings.Contains(out, "redis-pass") {
			t.Errorf("%s output leaks secret: %s", format, out)
		}
	}
	if cfg.Postgres.URL.Reveal() != validEnv()["API_POSTGRES_URL"] {
		t.Errorf("Reveal must return the real value")
	}
}

func TestVariables_ListsEveryVariable(t *testing.T) {
	want := []string{
		"API_HEALTH_CHECK_TIMEOUT", "API_HTTP_PORT", "API_HTTP_SHUTDOWN_TIMEOUT", "API_LOG_LEVEL",
		"API_POSTGRES_MAX_CONNS", "API_POSTGRES_URL", "API_REDIS_URL",
	}
	got := config.Variables()
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("Variables() = %v, want %v", got, want)
	}
}

func assertInvalidVars(t *testing.T, err error, vars ...string) {
	t.Helper()
	var cfgErr *config.Error
	if !errors.As(err, &cfgErr) {
		t.Fatalf("expected *config.Error, got %v", err)
	}
	var got []string
	for _, f := range cfgErr.Fields {
		got = append(got, f.Var)
	}
	slices.Sort(got)
	want := slices.Clone(vars)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("invalid vars = %v, want %v", got, want)
	}
	for _, v := range vars {
		if !strings.Contains(err.Error(), v) {
			t.Errorf("error message %q does not name %s", err.Error(), v)
		}
	}
}
