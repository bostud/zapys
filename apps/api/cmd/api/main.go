// Command api runs the zapys API.
//
//	api serve    start the HTTP server
//	api migrate  apply database migrations and exit
package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/bostud/zapys/apps/api/internal/bootstrap"
	"github.com/bostud/zapys/apps/api/internal/config"
	"github.com/bostud/zapys/apps/api/internal/platform/logger"
)

const usage = "usage: api <serve|migrate>"

func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

func run(args []string, stderr io.Writer) int {
	if len(args) != 1 || (args[0] != "serve" && args[0] != "migrate") {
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
