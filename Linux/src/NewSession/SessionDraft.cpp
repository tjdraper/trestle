#include "NewSession/SessionDraft.h"

#include <QCoro/QCoroFuture>

#include <algorithm>
#include <utility>

SessionDraft::SessionDraft(RunnersStore& runners, const QString& runnerId, QString folder, QObject* parent)
    : QObject(parent), m_runners(runners), m_runnerId(runnerId.isEmpty() ? runners.local()->linkId() : runnerId),
      m_folder(std::move(folder)) {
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
            m_lineId.clear();
            m_folder.clear();
        }
    }
    if (m_lineId.isEmpty() && chosen != nullptr) {
        const QList<LineRow> lines = chosen->lines();
        const auto usable = std::ranges::find_if(lines, [](const LineRow& line) { return line.isRunning() && !line.needsLogin(); });
        m_lineId = usable == lines.end() ? QString() : usable->lineId();
    }
    emit changed();
}

void SessionDraft::chooseRunner(const QString& runnerId) {
    if (runnerId != m_runnerId) {
        m_runnerId = runnerId;
        m_lineId.clear();
        m_folder.clear();
        forgetStarted();
        pickDefaults();
    }
}

void SessionDraft::setLineId(const QString& lineId) {
    if (lineId != m_lineId) {
        m_lineId = lineId;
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

QString SessionDraft::folderName() const {
    const QString name = m_folder.section(u'/', -1);
    return name.isEmpty() ? m_folder : name;
}

QVariantList SessionDraft::projects() const {
    QVariantList listed;
    RunnerLink* chosen = link();
    if (chosen == nullptr) {
        return listed;
    }
    QList<Project> projects = chosen->sessions().projects();
    std::ranges::stable_sort(projects, [](const Project& left, const Project& right) { return left.updatedAt > right.updatedAt; });
    for (const Project& project : std::as_const(projects)) {
        listed.append(QVariantMap{{QStringLiteral("name"), project.name}, {QStringLiteral("path"), project.path}});
    }
    return listed;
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
