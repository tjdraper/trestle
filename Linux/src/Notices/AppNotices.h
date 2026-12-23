#pragma once

#include "Notices/Notice.h"

#include <QList>
#include <QString>

class LauncherEntry;
class LocalRunnerService;
class RunnerLeftBehind;
class RunnerLink;

// What `AppUpdater` has found, which the notices store is told of, so it needs no updater of its own.
struct AppUpdate {
    QString waitingVersion;
    bool isInstalling = false;
    QString failure;

    bool operator==(const AppUpdate&) const = default;
};

// What's wrong with this copy of Trestle, or with the runner on this computer: an update waiting,
// the runner's move to this copy's version, a runner that isn't set to run at login, a transcript
// running under part of its sandbox, and the offer to add an AppImage to the launcher.
class AppNotices {
public:
    // `isSandboxPartial` is whether a transcript page ran under part of its sandbox (`TranscriptSandbox`).
    AppNotices(const AppUpdate& update, const RunnerLeftBehind& leftBehind, const LocalRunnerService& service, const RunnerLink& local,
               const LauncherEntry& launcher, bool isSandboxPartial);

    [[nodiscard]] QList<Notice> all() const;

    // Whether this computer's runner isn't running because it isn't turned on. A runner running some
    // other way, such as one started in a terminal, is fine.
    [[nodiscard]] bool isServiceMissing() const;

private:
    [[nodiscard]] QList<Notice> leftBehindNotices() const;
    [[nodiscard]] Notice serviceNotice() const;

    const AppUpdate& m_update;
    const RunnerLeftBehind& m_leftBehind;
    const LocalRunnerService& m_service;
    const RunnerLink& m_local;
    const LauncherEntry& m_launcher;
    bool m_isSandboxPartial;
};
