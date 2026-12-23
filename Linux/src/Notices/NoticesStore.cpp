#include "Notices/NoticesStore.h"

#include "Launcher/LauncherEntry.h"
#include "Notices/RunnerNotices.h"
#include "Runners/RunnerLink.h"
#include "Runners/RunnersStore.h"
#include "Runners/ThisComputer/LocalRunnerService.h"
#include "Runners/ThisComputer/RunnerLeftBehind.h"

#include <QVariantMap>

#include <algorithm>
#include <chrono>
#include <utility>

namespace {

const QString dismissedPairingKey = QStringLiteral("DismissedPairingFailures");

} // namespace

NoticesStore::NoticesStore(RunnersStore& runners, LocalRunnerService& service, RunnerLeftBehind& leftBehind, LauncherEntry& launcher,
                           QSettings& settings, bool appUpdatesItself, Clock clock, QObject* parent)
    : QObject(parent), m_runners(runners), m_service(service), m_leftBehind(leftBehind), m_launcher(launcher), m_settings(settings),
      m_appUpdatesItself(appUpdatesItself), m_clock(std::move(clock)) {
    const QVariantMap stored = m_settings.value(dismissedPairingKey).toMap();
    for (auto entry = stored.begin(); entry != stored.end(); ++entry) {
        m_dismissedPairingFailures.insert(entry.key(), QDateTime::fromString(entry.value().toString(), Qt::ISODate));
    }
    connect(&m_runners, &RunnersStore::linksChanged, this, &NoticesStore::follow);
    connect(&m_service, &LocalRunnerService::changed, this, &NoticesStore::refreshSoon);
    connect(&m_leftBehind, &RunnerLeftBehind::changed, this, &NoticesStore::refreshSoon);
    connect(&m_launcher, &LauncherEntry::changed, this, &NoticesStore::refreshSoon);
    // systemd doesn't say when the runner stops, but the runner's link does.
    connect(m_runners.local(), &RunnerLink::statusChanged, this, [this] {
        if (m_runners.local()->status() == RunnerLink::Status::Unreachable) {
            m_service.refresh();
        }
    });
    m_everyMinute.setInterval(std::chrono::minutes(1));
    connect(&m_everyMinute, &QTimer::timeout, this, &NoticesStore::refresh);
    m_everyMinute.start();
    follow();
}

void NoticesStore::setAppUpdate(const AppUpdate& update) {
    if (update != m_appUpdate) {
        m_appUpdate = update;
        refreshSoon();
    }
}

void NoticesStore::setSandboxPartial(bool isPartial) {
    if (isPartial != m_isSandboxPartial) {
        m_isSandboxPartial = isPartial;
        refreshSoon();
    }
}

void NoticesStore::follow() {
    for (RunnerLink* link : m_runners.links()) {
        disconnect(link, nullptr, this, nullptr);
        disconnect(link->lineForms(), nullptr, this, nullptr);
        disconnect(&link->sessions(), nullptr, this, nullptr);
        connect(link, &RunnerLink::statusChanged, this, &NoticesStore::refreshSoon);
        connect(link, &RunnerLink::linesChanged, this, &NoticesStore::refreshSoon);
        connect(link, &RunnerLink::runnerStatusChanged, this, &NoticesStore::refreshSoon);
        connect(link->lineForms(), &LineForms::changed, this, &NoticesStore::refreshSoon);
        connect(&link->sessions(), &RunnerSessions::changed, this, &NoticesStore::refreshSoon);
    }
    refreshSoon();
}

// A burst of the runners' notifications gathers the notices once.
void NoticesStore::refreshSoon() {
    if (!m_isRefreshing) {
        m_isRefreshing = true;
        QMetaObject::invokeMethod(this, &NoticesStore::refresh, Qt::QueuedConnection);
    }
}

void NoticesStore::refresh() {
    m_isRefreshing = false;
    const QDateTime now = m_clock();
    const AppNotices app(m_appUpdate, m_leftBehind, m_service, *m_runners.local(), m_launcher, m_isSandboxPartial);
    QList<Notice> gathered = app.all();
    for (RunnerLink* link : m_runners.links()) {
        // The service's notice already says why this computer's runner isn't running.
        if (link->isLocal() && app.isServiceMissing() && link->status() == RunnerLink::Status::Unreachable) {
            continue;
        }
        gathered += RunnerNotices(*link, m_dismissedPairingFailures.value(link->linkId()), now).all();
    }
    if (!m_appUpdatesItself) {
        for (Notice& notice : gathered) {
            notice.actions.removeIf([](const NoticeAction& action) { return action.kind == NoticeAction::Kind::CheckForAppUpdates; });
        }
    }

    m_firstSeen.removeIf([&gathered](const QHash<QString, QDateTime>::iterator& seen) {
        return std::ranges::none_of(gathered, [&seen](const Notice& notice) { return notice.noticeId == seen.key(); });
    });
    for (const Notice& notice : gathered) {
        if (!m_firstSeen.contains(notice.noticeId)) {
            m_firstSeen.insert(notice.noticeId, now);
        }
    }
    // Stable, so notices first seen together keep the order they're gathered in.
    std::ranges::stable_sort(gathered, [this](const Notice& left, const Notice& right) {
        return m_firstSeen.value(left.noticeId) > m_firstSeen.value(right.noticeId);
    });
    if (gathered != m_notices) {
        m_notices = std::move(gathered);
        emit changed();
    }
}

NoticesStore::Shows NoticesStore::perform(const NoticeAction& action) {
    RunnerLink* const runner = link(action.runnerId);
    switch (action.kind) {
    case NoticeAction::Kind::InstallAppUpdate:
    case NoticeAction::Kind::CheckForAppUpdates:
        return Shows::UpdateSheet;
    case NoticeAction::Kind::DismissRunnerFailure:
        m_leftBehind.dismissFailure();
        break;
    case NoticeAction::Kind::TurnOnRunner:
        m_service.install();
        break;
    case NoticeAction::Kind::OpenSettings:
    case NoticeAction::Kind::AnswerForms:
        return Shows::Settings;
    case NoticeAction::Kind::Reconnect:
        if (runner != nullptr) {
            runner->reconnect();
        }
        break;
    case NoticeAction::Kind::RecheckLines:
        if (runner != nullptr) {
            runner->recheckLines();
        }
        break;
    case NoticeAction::Kind::UpdateHarness:
        if (runner != nullptr) {
            runner->updateHarness(action.lineId);
        }
        break;
    case NoticeAction::Kind::LogIn:
        if (runner != nullptr) {
            runner->startLogin(action.lineId);
            return Shows::LoginSheet;
        }
        break;
    case NoticeAction::Kind::ShowSandboxFix:
        return Shows::SandboxSheet;
    case NoticeAction::Kind::AddToLauncher:
        m_launcher.add();
        break;
    case NoticeAction::Kind::DeclineLauncher:
        m_launcher.decline();
        break;
    case NoticeAction::Kind::DismissPairingFailures:
        if (runner != nullptr) {
            dismissPairingFailures(*runner);
        }
        break;
    }
    return Shows::Nothing;
}

RunnerLink* NoticesStore::link(const QString& runnerId) const {
    const QList<RunnerLink*> links = m_runners.links();
    const auto found = std::ranges::find(links, runnerId, &RunnerLink::linkId);
    return found == links.end() ? nullptr : *found;
}

void NoticesStore::dismissPairingFailures(const RunnerLink& link) {
    const std::optional<RunnerStatus>& status = link.runnerStatus();
    if (!status || !status->pairingFailures) {
        return;
    }
    m_dismissedPairingFailures.insert(link.linkId(), status->pairingFailures->latest);
    QVariantMap stored;
    for (auto entry = m_dismissedPairingFailures.cbegin(); entry != m_dismissedPairingFailures.cend(); ++entry) {
        stored.insert(entry.key(), entry.value().toString(Qt::ISODateWithMs));
    }
    m_settings.setValue(dismissedPairingKey, stored);
    refresh();
}
