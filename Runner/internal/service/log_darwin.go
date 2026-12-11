package service

/*
#include <os/log.h>
#include <stdlib.h>

static os_log_t trestle_log_create(const char *subsystem) {
	return os_log_create(subsystem, "runner");
}

// os_log_with_type is a macro, so Go can't call it directly. Every line is marked public because
// the runner logs only what AGENTS.md allows: decisions, kinds, counts, and durations.
static void trestle_log_write(os_log_t log, os_log_type_t type, const char *line) {
	os_log_with_type(log, type, "%{public}s", line);
}
*/
import "C"

import (
	"bytes"
	"log/slog"
	"os"
	"unsafe"
)

// LogSubsystem is the unified log's subsystem for the runner, for log show and log stream.
const LogSubsystem = "trestle.runner"

// NewLogger logs to standard error, for a runner in a terminal, and to the unified log, where a
// runner launchd started is read.
func NewLogger() *slog.Logger {
	// Never freed: os_log_create doesn't promise to copy it, and the log lasts as long as the process.
	osLog := C.trestle_log_create(C.CString(LogSubsystem))
	unified := newLevelHandler(func(level slog.Level, line []byte) {
		text := C.CString(string(bytes.TrimSuffix(line, []byte("\n"))))
		defer C.free(unsafe.Pointer(text))
		C.trestle_log_write(osLog, osLogType(level), text)
	}, withoutTimeAndLevel)
	return slog.New(slog.NewMultiHandler(slog.NewTextHandler(os.Stderr, nil), unified))
}

func osLogType(level slog.Level) C.os_log_type_t {
	switch {
	case level >= slog.LevelError:
		return C.OS_LOG_TYPE_ERROR
	case level >= slog.LevelWarn:
		return C.OS_LOG_TYPE_DEFAULT
	case level >= slog.LevelInfo:
		return C.OS_LOG_TYPE_INFO
	default:
		return C.OS_LOG_TYPE_DEBUG
	}
}
