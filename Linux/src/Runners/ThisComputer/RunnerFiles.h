#pragma once

#include <QString>

#include <optional>

// The runner's files: `trestle` and the lines it ships with, in `lines/`. A package installs them
// in `usr/lib/trestle`, beside the app's `usr/bin`. An AppImage carries them too, but its files are
// gone once it quits, so systemd runs a lasting copy of them instead, which the app keeps current.
namespace RunnerFiles {

// The folder holding the runner beside the app's binary, or empty when there isn't one.
[[nodiscard]] QString bundledFolder();

// Where an AppImage's runner is copied, in the user's data folder.
[[nodiscard]] QString lastingFolder();

[[nodiscard]] bool isAppImage();

// Replaces `trestle` and `lines/` in `destination` with those in `source`, renaming each over the
// old, so a runner running from `destination` keeps the files it started from until it restarts.
// Says why on failure. Runs off the main thread: it touches only files.
[[nodiscard]] std::optional<QString> copy(const QString& source, const QString& destination);

} // namespace RunnerFiles
