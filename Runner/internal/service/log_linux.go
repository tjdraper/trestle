package service

import (
	"fmt"
	"log/slog"
	"os"
)

// NewLogger logs to standard error. Under systemd that's the journal, which reads each line's
// priority from a <N> prefix and records the time itself.
func NewLogger() *slog.Logger {
	if os.Getenv("JOURNAL_STREAM") == "" {
		return slog.New(slog.NewTextHandler(os.Stderr, nil))
	}
	return slog.New(newLevelHandler(func(level slog.Level, line []byte) {
		_, _ = fmt.Fprintf(os.Stderr, "<%d>%s", journalPriority(level), line)
	}, withoutTimeAndLevel))
}

// journalPriority is syslog's priority for level.
func journalPriority(level slog.Level) int {
	switch {
	case level >= slog.LevelError:
		return 3
	case level >= slog.LevelWarn:
		return 4
	case level >= slog.LevelInfo:
		return 6
	default:
		return 7
	}
}
