#include "Session/SessionFollower.h"

#include "Runners/FailureText.h"
#include "Session/SessionItem.h"

#include <QCoro/QCoroFuture>

#include <algorithm>
#include <utility>

SessionFollower::SessionFollower(RunnersStore& runners, SessionReference reference, QObject* parent)
    : QObject(parent), m_runners(runners), m_reference(std::move(reference)) {
    connect(&m_runners, &RunnersStore::linksChanged, this, &SessionFollower::findLink);
    findLink();
}

SessionFollower::~SessionFollower() {
    if (const std::shared_ptr<RunnerConnection> connection = m_connection.lock()) {
        connection->call(QStringLiteral("session/unfollow"), {{QStringLiteral("sessionId"), m_reference.sessionId}});
    }
}

// A paired runner's link comes only once the keyring has been read, and pairing again replaces it.
void SessionFollower::findLink() {
    const QList<RunnerLink*> links = m_runners.links();
    const auto found = std::ranges::find(links, m_reference.runnerId, &RunnerLink::linkId);
    RunnerLink* link = found == links.end() ? nullptr : *found;
    if (link == m_link) {
        return;
    }
    if (m_link != nullptr) {
        m_link->disconnect(this);
        m_link->sessions().disconnect(this);
    }
    m_link = link;
    if (link != nullptr) {
        connect(link, &RunnerLink::statusChanged, this, &SessionFollower::openIfConnected);
        connect(link, &RunnerLink::notified, this, &SessionFollower::receive);
        connect(&link->sessions(), &RunnerSessions::changed, this, &SessionFollower::changed);
        openIfConnected();
    }
    emit changed();
}

void SessionFollower::openIfConnected() {
    const RunnerConnection::Ptr connection = m_link->connection();
    if (connection && connection != m_connection.lock() && !m_isGone) {
        m_connection = connection;
        open(m_link->shared_from_this());
    }
    emit changed();
}

QCoro::Task<> SessionFollower::open(RunnerLink::Ptr link) {
    const QPointer<SessionFollower> self = this;
    m_failure.clear();
    m_toldReading.reset();
    const bool reading = m_isReading;
    QJsonObject params{{QStringLiteral("sessionId"), m_reference.sessionId}, {QStringLiteral("readOnly"), true}};
    if (!reading) {
        params.insert(u"reading", false);
    }
    // Following again sends only what it missed, and leaves a mark as unread, which only opening the
    // session clears.
    if (!m_position.isEmpty()) {
        params.insert(u"after", m_position);
    }
    const RunnerConnection::Ptr connection = link->connection();
    // Made before it's waited for, since GCC 11 destroys a lambda's captures twice when it's made inside
    // the awaited call.
    const QFuture<RunnerConnection::Answer> opening =
        connection->call(QStringLiteral("session/open"), params, [self](const RunnerConnection::Answer& opened) {
            // Before the content, which comes right after the answer.
            if (!self.isNull() && opened.succeeded() && opened.value().value(u"replay").toString() != u"resumed") {
                self->m_messages.startReplay();
            }
        });
    const RunnerConnection::Answer answer = co_await opening;
    if (self.isNull() || connection != m_connection.lock()) {
        co_return;
    }
    if (!answer.succeeded()) {
        if (answer.failure().isRefusal(ErrorCode::notFound)) {
            end();
        } else if (answer.failure().kind != Failure::Kind::Closed) {
            m_failure = describeFailure(answer.failure());
            emit changed();
        }
        co_return;
    }
    m_toldReading = reading;
    sendReading(link);
}

void SessionFollower::setReading(bool reading) {
    m_isReading = reading;
    if (m_link != nullptr) {
        sendReading(m_link->shared_from_this());
    }
}

QCoro::Task<> SessionFollower::sendReading(RunnerLink::Ptr link) {
    if (!m_toldReading || *m_toldReading == m_isReading || m_isGone) {
        co_return;
    }
    const QPointer<SessionFollower> self = this;
    const bool reading = m_isReading;
    m_toldReading = reading;
    // Named, since GCC 11 crashes on one made inside the call it waits for.
    const QJsonObject params{{QStringLiteral("sessionId"), m_reference.sessionId}, {QStringLiteral("reading"), reading}};
    const std::optional<Failure> failure = co_await link->ask(QStringLiteral("session/setReading"), params);
    if (failure && !self.isNull() && m_toldReading == reading) {
        m_toldReading = !reading;
    }
}

void SessionFollower::receive(const RunnerNotification::Any& notification) {
    if (const auto* event = std::get_if<RunnerNotification::SessionEvent>(&notification)) {
        if (event->sessionId == m_reference.sessionId) {
            m_position = event->position;
            m_messages.apply(*event);
        }
    } else if (const auto* caughtUp = std::get_if<RunnerNotification::SessionCaughtUp>(&notification)) {
        if (caughtUp->sessionId == m_reference.sessionId) {
            m_messages.finishReplay();
            m_isLoaded = true;
            emit changed();
        }
    } else if (const auto* reset = std::get_if<RunnerNotification::SessionReset>(&notification)) {
        if (reset->sessionId == m_reference.sessionId) {
            m_messages.startReplay();
            m_isLoaded = false;
            emit changed();
        }
    } else if (const auto* state = std::get_if<RunnerNotification::SessionStateChanged>(&notification)) {
        endIfDeleted(*state);
    }
}

void SessionFollower::endIfDeleted(const RunnerNotification::SessionStateChanged& state) {
    if (state.sessionId == m_reference.sessionId && state.deleted) {
        end();
    }
}

void SessionFollower::end() {
    m_isGone = true;
    m_connection.reset();
    emit changed();
}

void SessionFollower::show(const QString& messageId) {
    if (!messageId.isEmpty()) {
        m_reference.messageId = messageId;
        emit jumpRequested();
    }
}

int SessionFollower::takeJump() {
    const int row = m_messages.rowOf(m_reference.messageId);
    if (m_isLoaded) {
        m_reference.messageId.clear();
    }
    return row;
}

std::optional<SessionSummary> SessionFollower::summary() const {
    return m_link == nullptr ? std::nullopt : m_link->sessions().session(m_reference.sessionId);
}

QString SessionFollower::title() const {
    const std::optional<SessionSummary> listed = summary();
    return listed ? SessionItem::titleOf(*listed) : tr("Session");
}

QString SessionFollower::location() const {
    if (m_link == nullptr) {
        return {};
    }
    const std::optional<SessionSummary> listed = summary();
    return listed ? SessionItem{.link = m_link->shared_from_this(), .summary = *listed}.location() : m_link->name();
}

QString SessionFollower::folder() const {
    const std::optional<SessionSummary> listed = summary();
    return listed ? listed->cwd : QString();
}

SessionStatus SessionFollower::status() const {
    const std::optional<SessionSummary> listed = summary();
    return listed ? SessionStatus(*listed) : SessionStatus();
}

QString SessionFollower::note() const {
    if (m_isGone) {
        return tr("This session was deleted.");
    }
    if (m_link == nullptr) {
        return tr("This computer isn’t paired with this session’s runner.");
    }
    if (!m_link->isConnected()) {
        return m_link->statusDetail();
    }
    return m_failure;
}
