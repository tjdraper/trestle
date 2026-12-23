#include "Notices/AppNotices.h"

#include "Launcher/LauncherEntry.h"
#include "Runners/RunnerLink.h"
#include "Runners/ThisComputer/LocalRunnerService.h"
#include "Runners/ThisComputer/RunnerLeftBehind.h"

#include <QCoreApplication>

namespace {

QString text(const char* source) {
    return QCoreApplication::translate("AppNotices", source);
}

} // namespace

AppNotices::AppNotices(const AppUpdate& update, const RunnerLeftBehind& leftBehind, const LocalRunnerService& service,
                       const RunnerLink& local, const LauncherEntry& launcher, bool isSandboxPartial)
    : m_update(update), m_leftBehind(leftBehind), m_service(service), m_local(local), m_launcher(launcher),
      m_isSandboxPartial(isSandboxPartial) {}

QList<Notice> AppNotices::all() const {
    QList<Notice> notices;
    if (!m_update.waitingVersion.isEmpty()) {
        notices.append({.noticeId = u"app/update/" + m_update.waitingVersion,
                        .symbol = QStringLiteral("down"),
                        .title = text("Trestle %1 is available").arg(m_update.waitingVersion),
                        .detail = m_update.failure.isEmpty()
                                      ? text("Installing it restarts Trestle, and this computer’s runner once the turns under way finish.")
                                      : m_update.failure,
                        .actions = {{.kind = NoticeAction::Kind::InstallAppUpdate, .runnerId = {}, .lineId = {}}},
                        .isBusy = m_update.isInstalling});
    }
    notices += leftBehindNotices();
    if (isServiceMissing()) {
        notices.append(serviceNotice());
    }
    if (m_isSandboxPartial) {
        notices.append({.noticeId = QStringLiteral("app/sandbox"),
                        .symbol = QStringLiteral("shield"),
                        .title = text("The transcript runs under part of its sandbox"),
                        .detail = text("This system keeps apps from using user namespaces, so each transcript page is walled off by "
                                       "Chromium’s system call filter alone. An AppArmor profile for Trestle turns on the rest."),
                        .actions = {{.kind = NoticeAction::Kind::ShowSandboxFix, .runnerId = {}, .lineId = {}}},
                        .isBusy = false});
    }
    if (m_launcher.isOffered()) {
        notices.append({.noticeId = QStringLiteral("app/launcher"),
                        .symbol = QStringLiteral("plus"),
                        .title = text("Add Trestle to the launcher?"),
                        .detail = m_launcher.failure().isEmpty()
                                      ? text("This AppImage isn’t in your app launcher yet. Adding it also lets it be pinned to a dock.")
                                      : m_launcher.failure(),
                        .actions = {{.kind = NoticeAction::Kind::AddToLauncher, .runnerId = {}, .lineId = {}},
                                    {.kind = NoticeAction::Kind::DeclineLauncher, .runnerId = {}, .lineId = {}}},
                        .isBusy = false});
    }
    return notices;
}

bool AppNotices::isServiceMissing() const {
    const LocalRunnerService::State state = m_service.state();
    return (state == LocalRunnerService::State::Off || state == LocalRunnerService::State::Stopped) && !m_local.isConnected();
}

QList<Notice> AppNotices::leftBehindNotices() const {
    switch (m_leftBehind.progress()) {
    case RunnerLeftBehind::Progress::Restarting:
        return {Notice{.noticeId = QStringLiteral("app/runner/restarting"),
                       .symbol = QStringLiteral("refresh"),
                       .title = text("Restarting this computer’s runner"),
                       .detail = m_leftBehind.turnsRunning() == 0
                                     ? text("It restarts into this copy’s version in a moment.")
                                     : text("It restarts into this copy’s version once the turns under way finish, for up to 10 minutes."),
                       .actions = {},
                       .isBusy = true}};
    case RunnerLeftBehind::Progress::Failed:
        return {Notice{.noticeId = QStringLiteral("app/runner/failed"),
                       .symbol = QStringLiteral("alert"),
                       .title = text("This computer’s runner didn’t update"),
                       .detail = m_leftBehind.failure(),
                       .actions = {{.kind = NoticeAction::Kind::DismissRunnerFailure, .runnerId = {}, .lineId = {}}},
                       .isBusy = false}};
    case RunnerLeftBehind::Progress::Idle:
        break;
    }
    return {};
}

Notice AppNotices::serviceNotice() const {
    const bool isStopped = m_service.state() == LocalRunnerService::State::Stopped;
    QString detail = isStopped ? text("It’s set to run at login, but isn’t running, such as after it was stopped by hand.")
                               : text("Sessions on this computer need it, and it keeps them going while Trestle is closed.");
    if (!m_service.failure().isEmpty()) {
        detail = m_service.failure();
    }
    return {.noticeId = isStopped ? QStringLiteral("app/service/stopped") : QStringLiteral("app/service/off"),
            .symbol = QStringLiteral("power"),
            .title = isStopped ? text("This computer’s runner is stopped") : text("This computer’s runner isn’t set to run at login"),
            .detail = detail,
            .actions = {{.kind = NoticeAction::Kind::TurnOnRunner, .runnerId = {}, .lineId = {}}},
            .isBusy = m_service.isInstalling()};
}
