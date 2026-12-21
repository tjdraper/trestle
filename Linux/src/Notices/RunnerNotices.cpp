#include "Notices/RunnerNotices.h"

#include "Runners/LineForms/LineForms.h"
#include "Runners/RunnerLink.h"

#include <QCoreApplication>
#include <QLocale>
#include <QStringList>

#include <algorithm>
#include <utility>

namespace {

QString text(const char* source) {
    return QCoreApplication::translate("RunnerNotices", source);
}

// "Weekly limit" reads as "weekly limit" mid-sentence.
QString lowercasedFirstWord(QString words) {
    if (!words.isEmpty()) {
        words[0] = words[0].toLower();
    }
    return words;
}

constexpr qint64 secondsInADay = qint64{24} * 60 * 60;

} // namespace

RunnerNotices::RunnerNotices(RunnerLink& link, QDateTime dismissedPairingFailure, QDateTime now)
    : m_link(link), m_dismissedPairingFailure(std::move(dismissedPairingFailure)), m_now(std::move(now)) {}

QList<Notice> RunnerNotices::all() const {
    const QString linkId = m_link.linkId();
    switch (m_link.status()) {
    case RunnerLink::Status::Connecting:
        return {};
    case RunnerLink::Status::Unreachable:
        return {unreachable()};
    case RunnerLink::Status::Refused:
        return {Notice{.noticeId = linkId + u"/refused",
                       .symbol = QStringLiteral("lock"),
                       .title = text("%1 needs pairing again").arg(m_link.name()),
                       .detail = m_link.statusDetail(),
                       .actions = {action(NoticeAction::Kind::OpenSettings)},
                       .isBusy = false}};
    case RunnerLink::Status::Incompatible: {
        const bool runnerIsNewer = m_link.isRunnerNewer();
        return {Notice{.noticeId = linkId + u"/incompatible",
                       .symbol = QStringLiteral("alert"),
                       .title = runnerIsNewer ? text("Trestle needs updating") : text("%1’s runner needs updating").arg(m_link.name()),
                       .detail = m_link.statusDetail(),
                       .actions = runnerIsNewer ? QList{action(NoticeAction::Kind::CheckForAppUpdates)} : QList<NoticeAction>{},
                       .isBusy = false}};
    }
    case RunnerLink::Status::Connected:
        break;
    }
    QList<Notice> notices = formNotices();
    for (const LineRow& row : m_link.lines()) {
        notices += lineNotices(row);
    }
    notices += folderNotices();
    notices += pairingNotices();
    return notices;
}

Notice RunnerNotices::unreachable() const {
    return {.noticeId = m_link.linkId() + u"/unreachable",
            .symbol = QStringLiteral("plug"),
            .title = m_link.isLocal() ? text("This computer’s runner isn’t running") : text("%1 isn’t answering").arg(m_link.name()),
            .detail = text("Trestle keeps trying, and connects once it’s back."),
            .actions = {action(NoticeAction::Kind::Reconnect)},
            .isBusy = false};
}

QList<Notice> RunnerNotices::formNotices() const {
    QList<Notice> notices;
    for (const LineForm* form : m_link.lineForms()->forms()) {
        const QString lineName = form->lineName().isEmpty() ? text("An agent") : form->lineName();
        notices.append({.noticeId = m_link.linkId() + u"/form/" + form->formId(),
                        .symbol = QStringLiteral("question"),
                        .title = text("%1 on %2 needs you").arg(lineName, m_link.name()),
                        .detail = text("It asks outside any session, such as for an MCP server’s login."),
                        .actions = {action(NoticeAction::Kind::AnswerForms)},
                        .isBusy = false});
    }
    return notices;
}

QList<Notice> RunnerNotices::lineNotices(const LineRow& row) const {
    const Line& line = row.line();
    const QString noticeId = m_link.linkId() + u'/' + line.lineId;
    const QString runner = m_link.name();
    QList<Notice> notices;
    switch (line.state) {
    case Line::State::HarnessMissing:
        // Only macOS blocks the login shell on a prompt, and the runner can't find the harness until
        // someone answers it there.
        if (line.harness.loginShellFailed && isMac()) {
            notices.append({.noticeId = noticeId + u"/prompt",
                            .symbol = QStringLiteral("hand"),
                            .title = text("%1’s runner is waiting on a macOS prompt").arg(runner),
                            .detail = text("Until someone answers it, such as for access to iCloud Drive or other folders, the runner "
                                           "can’t read the PATH its login shell sets up, so it can’t find %1. Look for the prompt on "
                                           "%2, or allow Trestle in System Settings under Privacy & Security.")
                                          .arg(line.name, runner),
                            .actions = {action(NoticeAction::Kind::RecheckLines)},
                            .isBusy = false});
        } else {
            notices.append({.noticeId = noticeId + u"/missing",
                            .symbol = QStringLiteral("question"),
                            .title = text("%1 isn’t on %2").arg(line.name, runner),
                            .detail = row.summary(),
                            .actions = {action(NoticeAction::Kind::RecheckLines)},
                            .isBusy = false});
        }
        break;
    case Line::State::HarnessTooOld:
        notices.append(harnessUpdate(row, noticeId + u"/tooOld", text("%1 on %2 is too old").arg(line.name, runner)));
        break;
    case Line::State::Crashed:
        notices.append({.noticeId = noticeId + u"/crashed",
                        .symbol = QStringLiteral("alert"),
                        .title = text("%1 on %2 keeps crashing").arg(line.name, runner),
                        .detail = text("The runner stopped restarting it. Restarting the runner starts it again."),
                        .actions = {},
                        .isBusy = false});
        break;
    case Line::State::Running:
        if (line.login == Line::Login::Unauthenticated) {
            notices.append({.noticeId = noticeId + u"/login",
                            .symbol = QStringLiteral("person"),
                            .title = text("%1 on %2 isn’t logged in").arg(line.name, runner),
                            .detail = text("Sessions there can’t start until someone logs in."),
                            .actions = {action(NoticeAction::Kind::LogIn, line.lineId)},
                            .isBusy = false});
        }
        if (!line.harness.latest.isEmpty()) {
            notices.append(
                harnessUpdate(row, noticeId + u"/update", text("%1 %2 is available on %3").arg(line.name, line.harness.latest, runner)));
        }
        notices += quotaNotices(row, noticeId);
        break;
    case Line::State::Starting:
    case Line::State::Restarting:
    case Line::State::Unknown:
        break;
    }
    return notices;
}

Notice RunnerNotices::harnessUpdate(const LineRow& row, const QString& noticeId, const QString& title) const {
    const Line& line = row.line();
    QString detail;
    if (row.isUpdatingHarness()) {
        detail = text("Updating…");
    } else if (!row.updateFailure().isEmpty()) {
        detail = row.updateFailure();
    } else if (row.isHarnessTooOld()) {
        detail = row.summary();
    } else {
        detail = text("%1 has %2. Updating runs %3’s own updater there.")
                     .arg(m_link.name(), line.harness.version.isEmpty() ? text("an older version") : line.harness.version, line.name);
    }
    return {.noticeId = noticeId,
            .symbol = QStringLiteral("down"),
            .title = title,
            .detail = detail,
            .actions = line.harness.updatable ? QList{action(NoticeAction::Kind::UpdateHarness, line.lineId)} : QList<NoticeAction>{},
            .isBusy = row.isUpdatingHarness()};
}

// Each limit the harness reached, until it resets. The line reports a limit again only when
// something changes, so one whose reset time passed is left out here.
QList<Notice> RunnerNotices::quotaNotices(const LineRow& row, const QString& noticeId) const {
    const Line& line = row.line();
    QList<Notice> notices;
    for (const Line::Quota::Pool& pool : line.quota.pools) {
        if (!pool.isExhausted()) {
            continue;
        }
        QDateTime resets;
        QString limit;
        for (const Line::Quota::Meter& meter : pool.meters) {
            if (!meter.isExceeded()) {
                continue;
            }
            if (limit.isEmpty()) {
                limit = meter.label;
            }
            if (meter.resetsAt.isValid() && (!resets.isValid() || meter.resetsAt > resets)) {
                resets = meter.resetsAt;
            }
        }
        if (resets.isValid() && resets <= m_now) {
            continue;
        }
        if (limit.isEmpty()) {
            limit = pool.label.isEmpty() ? text("usage limit") : pool.label;
        }
        notices.append({.noticeId = noticeId + u"/quota/" + pool.poolId,
                        .symbol = QStringLiteral("gauge"),
                        .title = text("%1 on %2 reached its %3").arg(line.name, m_link.name(), lowercasedFirstWord(limit)),
                        .detail = resets.isValid() ? text("Sessions there can’t continue until it resets %1.").arg(when(resets, m_now))
                                                   : text("Sessions there can’t continue until it resets."),
                        .actions = {},
                        .isBusy = false});
    }
    return notices;
}

QList<Notice> RunnerNotices::folderNotices() const {
    const QList<Project>& projects = m_link.sessions().projects();
    const QString runner = m_link.name();
    QList<Project> waiting;
    QList<Project> denied;
    for (const Project& project : projects) {
        if (project.access == Project::Access::Waiting) {
            waiting.append(project);
        } else if (project.access == Project::Access::Denied) {
            denied.append(project);
        }
    }
    QList<Notice> notices;
    if (!waiting.isEmpty()) {
        notices.append({.noticeId = m_link.linkId() + u"/folders/waiting",
                        .symbol = QStringLiteral("hand"),
                        .title = isMac() ? text("macOS is asking on %1 whether Trestle can open a folder").arg(runner)
                                         : text("%1 is slow to open a folder").arg(runner),
                        .detail = isMac() ? text("Sessions in %1 wait until someone answers the prompt on %2.").arg(names(waiting), runner)
                                          : text("Listing %1 hasn’t finished, so sessions there may stall.").arg(names(waiting)),
                        .actions = {},
                        .isBusy = false});
    }
    if (!denied.isEmpty()) {
        notices.append(
            {.noticeId = m_link.linkId() + u"/folders/denied",
             .symbol = QStringLiteral("folder"),
             .title = text("Sessions on %1 can’t use %2")
                          .arg(runner, denied.size() == 1 ? denied.constFirst().name : text("%1 projects").arg(denied.size())),
             .detail = isMac() ? text("macOS doesn’t let Trestle open %1. Allow it in System Settings under Privacy & Security, in "
                                      "Files and Folders or Full Disk Access.")
                                     .arg(names(denied))
                               : text("The runner on %1 isn’t allowed to open %2.").arg(runner, names(denied)),
             .actions = {},
             .isBusy = false});
    }
    return notices;
}

QList<Notice> RunnerNotices::pairingNotices() const {
    const std::optional<RunnerStatus>& status = m_link.runnerStatus();
    if (!status || !status->pairingFailures) {
        return {};
    }
    const RunnerStatus::PairingFailures& failures = *status->pairingFailures;
    // The runner doesn't say when its last failure ages out of the day it counts.
    if (failures.latest.secsTo(m_now) >= secondsInADay ||
        (m_dismissedPairingFailure.isValid() && m_dismissedPairingFailure >= failures.latest)) {
        return {};
    }
    const QString attempts = failures.count == 1 ? text("A pairing attempt") : text("%1 pairing attempts").arg(failures.count);
    NoticeAction dismiss = action(NoticeAction::Kind::DismissPairingFailures);
    return {Notice{.noticeId = m_link.linkId() + u"/pairing",
                   .symbol = QStringLiteral("shield"),
                   .title = text("%1 on %2 failed").arg(attempts, m_link.name()),
                   .detail = text("In the last day, the latest %1. A pairing code works once, for about 5 minutes, so an old code tried "
                                  "again fails. If it wasn’t you, check the devices paired with %2.")
                                 .arg(when(failures.latest, m_now), m_link.name()),
                   .actions = {action(NoticeAction::Kind::OpenSettings), dismiss},
                   .isBusy = false}};
}

bool RunnerNotices::isMac() const {
    return m_link.runnerStatus() && m_link.runnerStatus()->isMac();
}

NoticeAction RunnerNotices::action(NoticeAction::Kind kind, const QString& lineId) const {
    return {.kind = kind, .runnerId = m_link.linkId(), .lineId = lineId};
}

QString RunnerNotices::names(const QList<Project>& projects) {
    constexpr qsizetype shownAtMost = 3;
    QStringList shown;
    for (qsizetype index = 0; index < std::min(shownAtMost, projects.size()); ++index) {
        shown.append(projects.at(index).name);
    }
    if (projects.size() > shown.size()) {
        shown.append(text("%1 more").arg(projects.size() - shown.size()));
    }
    return QLocale().createSeparatedList(shown);
}

QString RunnerNotices::when(const QDateTime& time, const QDateTime& now) {
    const QDateTime local = time.toLocalTime();
    const QString clock = QLocale().toString(local.time(), QLocale::ShortFormat);
    if (local.date() == now.toLocalTime().date()) {
        return text("at %1").arg(clock);
    }
    return text("on %1 at %2").arg(QLocale().dayName(local.date().dayOfWeek()), clock);
}
