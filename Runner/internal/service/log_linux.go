package service

import (
	"fmt"
	"log/slog"
	"os"
	"syscall"
)

// NewLogger logs to standard error. Under systemd that's the journal, which reads each line's
// priority from a <N> prefix and records the time itself.
func NewLogger() *slog.Logger {
	if !isJournalStream(os.Getenv("JOURNAL_STREAM"), os.Stderr) {
		return slog.New(slog.NewTextHandler(os.Stderr, nil))
	}
	return slog.New(newLevelHandler(func(level slog.Level, line []byte) {
		_, _ = fmt.Fprintf(os.Stderr, "<%d>%s", journalPriority(level), line)
	}, withoutTimeAndLevel))
}

// isJournalStream reports whether f is the journal stream JOURNAL_STREAM names, as its
// "device:inode". A terminal started from a systemd unit inherits the variable, so it alone
// doesn't mean standard error is the journal (systemd.exec(5)).
func isJournalStream(value string, f *os.File) bool {
	info, err := f.Stat()
	if value == "" || err != nil {
		return false
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && value == fmt.Sprintf("%d:%d", st.Dev, st.Ino)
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
