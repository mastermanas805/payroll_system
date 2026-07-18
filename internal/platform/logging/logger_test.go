package logging

import (
	"log/slog"
	"testing"
)

func TestNew_ReturnsNonNilLogger(t *testing.T) {
	logger := New(slog.LevelInfo)
	if logger == nil {
		t.Fatal("New() returned nil logger")
	}
}

func TestNew_LogsAtVariousLevelsWithoutPanicking(t *testing.T) {
	levels := []slog.Level{slog.LevelDebug, slog.LevelInfo, slog.LevelWarn, slog.LevelError}

	for _, level := range levels {
		logger := New(level)
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("logging at level %v panicked: %v", level, r)
				}
			}()
			logger.Debug("debug message", "k", "v")
			logger.Info("info message", "k", "v")
			logger.Warn("warn message", "k", "v")
			logger.Error("error message", "k", "v")
		}()
	}
}
