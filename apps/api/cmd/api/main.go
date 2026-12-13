// Command api runs the zapys API.
//
//	api serve        start the HTTP server
//	api migrate      apply database migrations and exit
//	api healthcheck  exit 0 if this instance's /api/healthz answers 200
//	                 (container HEALTHCHECK; the image has no shell or curl)
package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
	_ "time/tzdata" // IANA zones of organizations; the distroless image has no zoneinfo

	"github.com/bostud/zapys/apps/api/internal/bootstrap"
	"github.com/bostud/zapys/apps/api/internal/config"
	"github.com/bostud/zapys/apps/api/internal/platform/logger"
)

const usage = "usage: api <serve|migrate|healthcheck>"

func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

func run(args []string, stderr io.Writer) int {
	if len(args) != 1 || (args[0] != "serve" && args[0] != "migrate" && args[0] != "healthcheck") {
		_, _ = fmt.Fprintln(stderr, usage)
		return 2
	}

	cfg, err := config.FromEnv()
	if err != nil {
		// Fail fast: nothing is opened before configuration is valid (ADR-0004).
		slog.New(slog.NewJSONHandler(stderr, nil)).Error("invalid configuration", "error", err.Error())
		return 1
	}

	log := logger.New(os.Stdout, cfg.Log.Level)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	switch args[0] {
	case "serve":
		return serve(ctx, cfg, log)
	case "healthcheck":
		return healthcheck(ctx, cfg)
	default:
		return migrate(ctx, cfg, log)
	}
}

func serve(ctx context.Context, cfg config.Config, log *slog.Logger) int {
	app, err := bootstrap.New(ctx, cfg, log)
	if err != nil {
		log.Error("startup failed", "error", err.Error())
		return 1
	}
	defer app.Close()

	if err := app.Serve(ctx); err != nil {
		log.Error("server stopped with error", "error", err.Error())
		return 1
	}
	log.Info("server stopped")
	return 0
}

func migrate(ctx context.Context, cfg config.Config, log *slog.Logger) int {
	if err := bootstrap.Migrate(ctx, cfg, log); err != nil {
		log.Error("migration failed", "error", err.Error())
		return 1
	}
	return 0
}

func healthcheck(ctx context.Context, cfg config.Config) int {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	url := "http://127.0.0.1:" + strconv.Itoa(cfg.HTTP.Port) + "/api/healthz"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 1
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 1
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
