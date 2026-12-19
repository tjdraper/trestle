#pragma once

// Sends every Qt log message to the systemd journal as `trestle-app`, so
// `journalctl --user -t trestle-app` finds it. Qt's own journal output sets no
// identifier. Messages also go to standard error when QT_FORCE_STDERR_LOGGING is
// set, or when there is no journal to write to.
namespace JournalLog {
void install();
}
