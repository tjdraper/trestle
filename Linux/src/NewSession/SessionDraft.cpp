#include "NewSession/SessionDraft.h"

#include <QCoro/QCoroFuture>

#include <algorithm>
#include <utility>

namespace {

bool isUsable(const LineRow& line) {
    return line.isRunning() && !line.needsLogin();
}

Choice folderChoice(const QString& path, const QString& name) {
    return {.key = path, .title = name.isEmpty() ? path : name, .detail = path, .symbol = QStringLiteral("folder")};
}

} // namespace

SessionDraft::SessionDraft(RunnersStore& runners, const DraftPlace& place, QObject* parent)
    : QObject(parent), m_runners(runners), m_runnerId(place.runnerId.isEmpty() ? runners.local()->linkId() : place.runnerId),
      m_lineId(place.lineId), m_folder(place.folder), m_inherited(place.options), m_held(place.options.inheritedChanges()) {
    connect(&m_runners, &RunnersStore::linksChanged, this, &SessionDraft::followRunners);
    followRunners();
}

void SessionDraft::followRunners() {
    for (RunnerLink* link : m_runners.links()) {
        connect(link, &RunnerLink::statusChanged, this, &SessionDraft::pickDefaults, Qt::UniqueConnection);
        connect(link, &RunnerLink::linesChanged, this, &SessionDraft::pickDefaults, Qt::UniqueConnection);
        connect(&link->sessions(), &RunnerSessions::changed, this, &SessionDraft::changed, Qt::UniqueConnection);
    }
    pickDefaults();
}

RunnerLink* SessionDraft::link() const {
    const QList<RunnerLink*> links = m_runners.links();
    const auto found = std::ranges::find(links, m_runnerId, &RunnerLink::linkId);
    return found == links.end() ? nullptr : *found;
}

void SessionDraft::pickDefaults() {
    if (m_isStarting || m_started != nullptr) {
        emit changed();
        return;
    }
    const RunnerLink* chosen = link();
    const bool isTrying = chosen != nullptr && (chosen->isConnected() || chosen->status() == RunnerLink::Status::Connecting);
    if (!isTrying) {
        const QList<RunnerLink*> links = m_runners.links();
        const auto connected = std::ranges::find_if(links, &RunnerLink::isConnected);
        if (connected != links.end()) {
            chosen = *connected;
            m_runnerId = chosen->linkId();
            useLine({});
            m_folder.clear();
        }
    }
    if (m_lineId.isEmpty() && chosen != nullptr) {
        const QList<LineRow> lines = chosen->lines();
        const auto usable = std::ranges::find_if(lines, isUsable);
        useLine(usable == lines.end() ? QString() : usable->lineId());
    }
    emit changed();
}

void SessionDraft::chooseRunner(const QString& runnerId) {
    if (runnerId != m_runnerId) {
        m_runnerId = runnerId;
        useLine({});
        m_folder.clear();
        forgetStarted();
        pickDefaults();
    }
}

void SessionDraft::useLine(const QString& lineId) {
    if (lineId != m_lineId) {
        m_lineId = lineId;
        m_inherited = {};
        m_held.clear();
    }
}

void SessionDraft::setLineId(const QString& lineId) {
    if (lineId != m_lineId) {
        useLine(lineId);
        forgetStarted();
        emit changed();
    }
}

void SessionDraft::setFolder(const QString& folder) {
    if (folder != m_folder) {
        m_folder = folder;
        forgetStarted();
        emit changed();
    }
}

QList<Choice> SessionDraft::runnerChoices() const {
    QList<Choice> choices;
    for (const RunnerLink* each : m_runners.links()) {
        choices.append({.key = each->linkId(),
                        .title = each->name(),
                        .detail = each->isConnected() ? QString() : each->statusSummary(),
                        .symbol = each->isLocal() ? QStringLiteral("computer") : QStringLiteral("server"),
                        .isEnabled = each->isConnected()});
    }
    return choices;
}

QList<Choice> SessionDraft::agentChoices() const {
    const RunnerLink* chosen = link();
    QList<Choice> choices;
    for (const LineRow& line : chosen == nullptr ? QList<LineRow>() : chosen->lines()) {
        choices.append({.key = line.lineId(),
                        .title = line.name(),
                        .detail = isUsable(line) ? QString() : line.summary(),
                        .symbol = QStringLiteral("terminal"),
                        .isEnabled = isUsable(line)});
    }
    return choices;
}

QList<Choice> SessionDraft::folderChoices() const {
    RunnerLink* chosen = link();
    QList<Project> projects = chosen == nullptr ? QList<Project>() : chosen->sessions().projects();
    std::ranges::stable_sort(projects, [](const Project& left, const Project& right) { return left.updatedAt > right.updatedAt; });
    QList<Choice> choices;
    if (!m_folder.isEmpty() && std::ranges::find(projects, m_folder, &Project::path) == projects.end()) {
        choices.append(folderChoice(m_folder, m_folder.section(u'/', -1)));
    }
    for (const Project& project : std::as_const(projects)) {
        choices.append(folderChoice(project.path, project.name));
    }
    return choices;
}

SessionOptions SessionDraft::options() const {
    const RunnerLink* chosen = link();
    const Line line = chosen == nullptr ? Line() : chosen->line(m_lineId).value_or(Line());
    SessionOptions options = line.offeredOptions;
    if (!options.isEmpty() && !m_inherited.isEmpty()) {
        options = options.takingModelAndEffort(m_inherited);
    }
    QList<OptionChange> taken = m_held;
    taken.removeIf([&](const OptionChange& change) { return !options.takes(change, line.oversight); });
    return options.applying(taken);
}

void SessionDraft::hold(const OptionChange& change) {
    OptionChange::hold(m_held, change);
    emit changed();
}

void SessionDraft::forgetHeld(const QList<OptionChange>& applied) {
    m_held.removeIf([&applied](const OptionChange& held) { return applied.contains(held); });
}

bool SessionDraft::canStart() const {
    const RunnerLink* chosen = link();
    return !m_isStarting && chosen != nullptr && chosen->isConnected() && !m_lineId.isEmpty() && !m_folder.isEmpty();
}

void SessionDraft::forgetStarted() {
    if (m_started != nullptr) {
        m_started->deleteLater();
        m_started = nullptr;
    }
}

QCoro::Task<Outcome<SessionFollower*>> SessionDraft::startSession() {
    const Failure closed{.kind = Failure::Kind::Closed, .message = {}, .data = {}};
    if (m_started != nullptr) {
        co_return m_started.get();
    }
    if (!canStart()) {
        co_return closed;
    }
    const QPointer<SessionDraft> self = this;
    const RunnerConnection::Ptr connection = link()->connection();
    const QString runnerId = m_runnerId;
    m_isStarting = true;
    emit changed();
    const QJsonObject params{{QStringLiteral("lineId"), m_lineId}, {QStringLiteral("cwd"), m_folder}};
    // Made before it's waited for, as GCC 11 needs for a call given a lambda. The runner follows a new
    // session for the connection that started it, and its content comes right after the answer.
    const QFuture<RunnerConnection::Answer> starting =
        connection->call(QStringLiteral("session/new"), params, [self, connection, runnerId](const RunnerConnection::Answer& answer) {
            const OpenedSession opened = answer.succeeded() ? OpenedSession::read(answer.value()) : OpenedSession();
            if (!self.isNull() && opened.session) {
                const SessionReference reference{.runnerId = runnerId, .sessionId = opened.session->sessionId};
                self->m_started = new SessionFollower(self->m_runners, reference, connection, opened);
                self->m_started->setParent(self);
            }
        });
    const RunnerConnection::Answer answer = co_await starting;
    if (self.isNull()) {
        co_return closed;
    }
    m_isStarting = false;
    emit changed();
    if (!answer.succeeded()) {
        co_return answer.failure();
    }
    if (m_started == nullptr) {
        co_return Failure{.kind = Failure::Kind::Malformed, .message = {}, .data = {}};
    }
    co_return m_started.get();
}

void SessionDraft::sent() {
    if (SessionFollower* follower = std::exchange(m_started, nullptr)) {
        emit started(follower);
    }
}
