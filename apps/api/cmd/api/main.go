// Command api runs the zapys API.
//
//	api serve    start the HTTP server
//	api migrate  apply database migrations and exit
package main

import (
	"fmt"
	"io"
	"log/slog"
	"os"

	"github.com/bostud/zapys/apps/api/internal/config"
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

	switch args[0] {
	case "serve":
		return serve(cfg, stderr)
	default:
		return migrate(cfg, stderr)
	}
}

func serve(_ config.Config, stderr io.Writer) int {
	_, _ = fmt.Fprintln(stderr, "serve: not implemented yet")
	return 1
}

func migrate(_ config.Config, stderr io.Writer) int {
	_, _ = fmt.Fprintln(stderr, "migrate: not implemented yet")
	return 1
}
