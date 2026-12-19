#include "NewSession/SessionDraft.h"

#include "Runners/FailureText.h"

#include <QCoro/QCoroFuture>
#include <QJsonArray>
#include <QPointer>
#include <QUuid>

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
    if (m_isStarting || !m_startedId.isEmpty()) {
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
        m_startedId.clear();
        pickDefaults();
    }
}

void SessionDraft::setLineId(const QString& lineId) {
    if (lineId != m_lineId) {
        m_lineId = lineId;
        m_startedId.clear();
        emit changed();
    }
}

void SessionDraft::setFolder(const QString& folder) {
    if (folder != m_folder) {
        m_folder = folder;
        m_startedId.clear();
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

void SessionDraft::setPrompt(const QString& prompt) {
    if (prompt != m_prompt) {
        m_prompt = prompt;
        m_promptKey.clear();
        emit changed();
    }
}

bool SessionDraft::canStart() const {
    const RunnerLink* chosen = link();
    return !m_isStarting && chosen != nullptr && chosen->isConnected() && !m_lineId.isEmpty() && !m_folder.isEmpty() &&
           !m_prompt.trimmed().isEmpty();
}

void SessionDraft::start() {
    if (canStart()) {
        send(link()->shared_from_this());
    }
}

QCoro::Task<> SessionDraft::send(RunnerLink::Ptr link) {
    const QPointer<SessionDraft> self = this;
    m_isStarting = true;
    m_failure.clear();
    if (m_promptKey.isEmpty()) {
        m_promptKey = QUuid::createUuid().toString(QUuid::WithoutBraces);
    }
    emit changed();
    // Kept apart from the draft, whose tab can close while the runner answers.
    const QString prompt = m_prompt;
    const QString promptKey = m_promptKey;
    QString sessionId = m_startedId;
    std::optional<Failure> failure;
    if (sessionId.isEmpty()) {
        const RunnerConnection::Ptr connection = link->connection();
        const QJsonObject params{{QStringLiteral("lineId"), m_lineId}, {QStringLiteral("cwd"), m_folder}};
        const RunnerConnection::Answer answer = co_await connection->call(QStringLiteral("session/new"), params);
        if (answer.succeeded()) {
            sessionId = answer.value().value(u"session").toObject().value(u"sessionId").toString();
        } else {
            failure = answer.failure();
        }
    }
    if (!failure) {
        if (!self.isNull()) {
            m_startedId = sessionId;
        }
        const QJsonObject text{{QStringLiteral("type"), QStringLiteral("text")}, {QStringLiteral("text"), prompt}};
        // Named, since GCC 11 crashes on one made inside the call it waits for.
        const QJsonObject params{{QStringLiteral("sessionId"), sessionId},
                                 {QStringLiteral("idempotencyKey"), promptKey},
                                 {QStringLiteral("prompt"), QJsonArray{text}}};
        failure = co_await link->ask(QStringLiteral("session/prompt"), params);
    }
    if (self.isNull()) {
        co_return;
    }
    m_isStarting = false;
    if (failure) {
        m_failure = describeFailure(*failure);
    }
    emit changed();
    if (!failure) {
        emit started({.runnerId = link->linkId(), .sessionId = sessionId});
    }
}
