package logger

import (
	"io"
	"log/slog"
)

// New returns a JSON logger writing records at level and above to w.
// config.Secret values render as "***" through slog.LogValuer and json.Marshaler.
func New(w io.Writer, level slog.Level) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level}))
}
