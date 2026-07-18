package logging

import (
	"log/slog"
	"os"
)

// New builds the process-wide structured logger: JSON to stdout, level
// configurable so tests can run quiet.
func New(level slog.Level) *slog.Logger {
	handler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level})
	return slog.New(handler)
}
