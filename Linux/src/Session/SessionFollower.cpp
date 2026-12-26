#include "Session/SessionFollower.h"

#include "Runners/FailureText.h"
#include "Session/SessionItem.h"
#include "Session/Transcript/SessionPieceLoader.h"

#include <QCoro/QCoroFuture>

#include <algorithm>
#include <utility>

SessionFollower::SessionFollower(RunnersStore& runners, SessionReference reference, QObject* parent)
    : QObject(parent), m_runners(runners), m_reference(std::move(reference)) {
    watchRunners();
}

SessionFollower::SessionFollower(RunnersStore& runners, SessionReference reference, const RunnerConnection::Ptr& connection,
                                 const OpenedSession& started)
    : m_runners(runners), m_reference(std::move(reference)), m_connection(connection), m_isReading(true), m_toldReading(true),
      m_isOpenInLine(true) {
    begin(started);
    watchRunners();
}

SessionFollower::~SessionFollower() {
    if (const std::shared_ptr<RunnerConnection> connection = m_connection.lock()) {
        connection->call(QStringLiteral("session/unfollow"), {{QStringLiteral("sessionId"), m_reference.sessionId}});
    }
}

void SessionFollower::watchRunners() {
    connect(&m_runners, &RunnersStore::linksChanged, this, &SessionFollower::findLink);
    findLink();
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
        connect(link, &RunnerLink::linesChanged, this, &SessionFollower::changed);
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
    if (connection && !m_isGone) {
        SessionPieceLoader::on(connection)->add(this);
    }
    emit changed();
}

QCoro::Task<std::optional<Failure>> SessionFollower::open(RunnerLink::Ptr link) {
    const QPointer<SessionFollower> self = this;
    m_failure.clear();
    m_toldReading.reset();
    const bool reading = m_isReading;
    const RunnerConnection::Ptr connection = link->connection();
    if (!connection) {
        co_return Failure{.kind = Failure::Kind::Closed, .message = {}, .data = {}};
    }
    QJsonObject params{{QStringLiteral("sessionId"), m_reference.sessionId}};
    if (!m_isOpenInLine) {
        params.insert(u"readOnly", true);
    }
    if (!reading) {
        params.insert(u"reading", false);
    }
    // Following again sends only what it missed, and leaves a mark as unread, which only opening the
    // session clears.
    if (!m_position.isEmpty()) {
        params.insert(u"after", m_position);
    }
    if (connection->sendsPieces()) {
        params.insert(u"tail", SessionPieceLoader::tail);
    }
    // Made before it's waited for, since GCC 11 destroys a lambda's captures twice when it's made inside
    // the awaited call.
    const QFuture<RunnerConnection::Answer> opening =
        connection->call(QStringLiteral("session/open"), params, [self](const RunnerConnection::Answer& opened) {
            // Before the content, which comes right after the answer.
            if (!self.isNull() && opened.succeeded()) {
                self->begin(OpenedSession::read(opened.value()));
            }
        });
    const RunnerConnection::Answer answer = co_await opening;
    if (self.isNull() || connection != m_connection.lock()) {
        co_return Failure{.kind = Failure::Kind::Closed, .message = {}, .data = {}};
    }
    if (!answer.succeeded()) {
        if (answer.failure().isRefusal(ErrorCode::notFound)) {
            end();
        } else if (answer.failure().kind != Failure::Kind::Closed) {
            m_failure = describeFailure(answer.failure());
            emit changed();
        }
        co_return answer.failure();
    }
    m_toldReading = reading;
    SessionPieceLoader::on(connection)->wake();
    sendReading(link);
    co_return std::nullopt;
}

QCoro::Task<std::optional<Failure>> SessionFollower::openInLine() {
    if (m_isOpenInLine) {
        co_return std::nullopt;
    }
    if (m_link == nullptr) {
        co_return Failure{.kind = Failure::Kind::Closed, .message = {}, .data = {}};
    }
    const QPointer<SessionFollower> self = this;
    m_isOpenInLine = true;
    const std::optional<Failure> failure = co_await open(m_link->shared_from_this());
    if (failure && !self.isNull()) {
        // It's still followed read-only, so the failure belongs to what was being sent.
        m_isOpenInLine = false;
        m_failure.clear();
        m_toldReading = m_isReading;
        promptFailed(*failure);
    }
    co_return failure;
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

void SessionFollower::begin(const OpenedSession& opened) {
    if (opened.session) {
        m_openedSummary = opened.session;
        m_state = opened.session->state;
        m_turnStartedAt = opened.session->turnStartedAt;
        m_background = opened.session->background;
    }
    if (opened.isFull) {
        m_info = {.options = opened.options.value_or(SessionOptions()), .commands = {}, .usage = std::nullopt, .suggestion = {}};
        m_position.clear();
        m_waiting.clear();
        for (const TranscriptEvent& event : opened.standing) {
            receiveStanding(event);
        }
        m_transcript.startOver(opened.earlier, opened.session ? opened.session->title : QString());
        m_wants = {};
        emit transcriptChanged(SessionTranscript::StartedOver{});
    } else if (opened.options) {
        // Opening a followed session in its line resumes after what this has, and its options are the
        // line's answer.
        m_info.options = *opened.options;
    }
    m_refusedPieces = false;
    m_isCaughtUp = false;
    emit changed();
}

void SessionFollower::receive(const RunnerNotification::Any& notification) {
    if (const auto* event = std::get_if<RunnerNotification::SessionEvent>(&notification)) {
        if (event->sessionId == m_reference.sessionId) {
            learn(event->params);
            draw(QStringLiteral("session/event"), event->position, event->params);
        }
    } else if (const auto* asked = std::get_if<RunnerNotification::PersonAsked>(&notification)) {
        if (asked->sessionId == m_reference.sessionId) {
            ask(asked->request);
            const bool isForm = asked->request.kind == PersonRequest::Kind::Form;
            draw(isForm ? QStringLiteral("form/requested") : QStringLiteral("permission/requested"), asked->position, asked->params);
        }
    } else if (const auto* answered = std::get_if<RunnerNotification::PersonAnswered>(&notification)) {
        if (answered->sessionId == m_reference.sessionId) {
            resolve(answered->answer);
            const bool isForm = answered->kind == PersonRequest::Kind::Form;
            draw(isForm ? QStringLiteral("form/resolved") : QStringLiteral("permission/resolved"), answered->position, answered->params);
        }
    } else if (const auto* caughtUp = std::get_if<RunnerNotification::SessionCaughtUp>(&notification)) {
        if (caughtUp->sessionId == m_reference.sessionId) {
            m_isCaughtUp = true;
            m_isLoaded = true;
            emit transcriptChanged(SessionTranscript::CaughtUp{});
            emit changed();
            if (const std::shared_ptr<RunnerConnection> connection = m_connection.lock()) {
                SessionPieceLoader::on(connection)->wake();
            }
        }
    } else if (const auto* reset = std::get_if<RunnerNotification::SessionReset>(&notification)) {
        if (reset->sessionId == m_reference.sessionId) {
            begin(reset->opened);
        }
    } else if (const auto* state = std::get_if<RunnerNotification::SessionStateChanged>(&notification);
               state != nullptr && state->sessionId == m_reference.sessionId) {
        receiveState(*state);
    }
}

void SessionFollower::receiveState(const RunnerNotification::SessionStateChanged& state) {
    if (state.deleted) {
        end();
        return;
    }
    m_state = state.state;
    m_turnStartedAt = state.turnStartedAt;
    m_canTakeOver = state.canTakeOver;
    m_queued = state.queued;
    m_background = state.background;
    if (state.errorCode || !state.stopReason.isEmpty()) {
        m_needsLogin = state.errorCode == ErrorCode::loginRequired;
    }
    emit changed();
}

// What came before the part the runner sent. It's drawn with its piece, and its position says nothing
// about how far this device has got.
void SessionFollower::receiveStanding(const TranscriptEvent& event) {
    const RunnerNotification::Any notification =
        RunnerNotification::read(event.value(u"method").toString(), event.value(u"params").toObject());
    if (const auto* update = std::get_if<RunnerNotification::SessionEvent>(&notification)) {
        learn(update->params);
    } else if (const auto* asked = std::get_if<RunnerNotification::PersonAsked>(&notification)) {
        ask(asked->request);
    }
}

void SessionFollower::learn(const QJsonObject& params) {
    if (!params.value(u"subagent").toString().isEmpty()) {
        return;
    }
    // A streaming reply is thousands of updates that say nothing here, so views hear only of others.
    if (m_info.apply(params.value(u"update").toObject()) && m_isCaughtUp) {
        emit changed();
    }
}

void SessionFollower::ask(const PersonRequest& request) {
    if (std::ranges::find(m_waiting, request.requestId, &PersonRequest::requestId) == m_waiting.end()) {
        m_waiting.append(request);
        emit changed();
    }
}

void SessionFollower::resolve(const PersonAnswer& answer) {
    const auto found = std::ranges::find(m_waiting, answer.requestId, &PersonRequest::requestId);
    if (found == m_waiting.end()) {
        return;
    }
    const QString option = found->optionName(answer.optionId);
    m_waiting.erase(found);
    // A request cancelled with its turn, or answered here, just leaves.
    const bool answeredHere = m_answering.remove(answer.requestId);
    if (m_isCaughtUp && !answeredHere && !answer.answeredBy.isEmpty()) {
        m_answeredElsewhere =
            option.isEmpty() ? tr("Answered on %1").arg(answer.answeredBy) : tr("Answered on %1: %2").arg(answer.answeredBy, option);
    }
    emit changed();
}

void SessionFollower::answerFailed(const QString& requestId, const Failure& failure) {
    m_answering.remove(requestId);
    // The resolution has arrived or is on its way, and takes the request away.
    if (failure.isRefusal(ErrorCode::alreadyAnswered)) {
        const QString device = failure.data.toObject().value(u"answeredBy").toObject().value(u"name").toString();
        if (!device.isEmpty()) {
            m_answeredElsewhere = tr("Answered on %1").arg(device);
            emit changed();
        }
    }
}

void SessionFollower::forgetAnswer() {
    if (!m_answeredElsewhere.isEmpty()) {
        m_answeredElsewhere.clear();
        emit changed();
    }
}

void SessionFollower::applied(const OptionChange& change) {
    m_info.options = m_info.options.applying({change});
    emit changed();
}

void SessionFollower::promptFailed(const Failure& failure) {
    if (failure.isRefusal(ErrorCode::loginRequired)) {
        m_needsLogin = true;
        emit changed();
    }
}

void SessionFollower::loginSucceeded() {
    if (m_needsLogin) {
        m_needsLogin = false;
        emit changed();
    }
}

void SessionFollower::draw(const QString& method, const QString& position, const QJsonObject& params) {
    if (!position.isEmpty()) {
        m_position = position;
    }
    const TranscriptEvent event{{QStringLiteral("method"), method}, {QStringLiteral("params"), params}};
    m_transcript.append(event);
    emit transcriptChanged(SessionTranscript::Appended{event});
}

void SessionFollower::end() {
    m_isGone = true;
    m_connection.reset();
    emit changed();
}

void SessionFollower::setWants(const SessionWants& wants) {
    if (wants == m_wants) {
        return;
    }
    m_wants = wants;
    if (const std::shared_ptr<RunnerConnection> connection = m_connection.lock()) {
        SessionPieceLoader::on(connection)->wake();
    }
}

void SessionFollower::setHasPage() {
    m_hasPage = true;
    if (const std::shared_ptr<RunnerConnection> connection = m_connection.lock()) {
        SessionPieceLoader::on(connection)->wake();
    }
}

bool SessionFollower::takesPiecesOn(const RunnerConnection* connection) const {
    return m_hasPage && m_isCaughtUp && m_toldReading.has_value() && !m_refusedPieces && m_connection.lock().get() == connection;
}

void SessionFollower::receivePiece(const SessionPiece& piece, SessionTranscript::Place place) {
    const SessionTranscript::Change change = m_transcript.prepend(piece, place);
    // A piece already on its way can hold what a person jumped to, and the runner, asked for what's
    // before that piece, would say there's no such message.
    if (m_wants.jump && m_transcript.reaches(*m_wants.jump)) {
        m_wants.jump.reset();
    }
    emit transcriptChanged(change);
}

void SessionFollower::receiveJump(const SessionPiece& piece) {
    m_wants.jump.reset();
    emit transcriptChanged(m_transcript.jump(piece));
}

void SessionFollower::jumpFailed() {
    m_wants.jump.reset();
    emit transcriptChanged(SessionTranscript::JumpFailed{});
}

void SessionFollower::piecesRefused() {
    m_refusedPieces = true;
    if (m_wants.jump) {
        jumpFailed();
    }
}

void SessionFollower::receiveImage(const QString& imageId, const std::optional<QByteArray>& data) {
    m_wants.images.removeAll(imageId);
    emit imageReceived(imageId, data);
}

void SessionFollower::show(const QString& messageId) {
    if (!messageId.isEmpty()) {
        m_reference.messageId = messageId;
        emit jumpRequested();
    }
}

QString SessionFollower::takeJump() {
    return std::exchange(m_reference.messageId, {});
}

std::optional<SessionSummary> SessionFollower::summary() const {
    const std::optional<SessionSummary> listed = m_link == nullptr ? std::nullopt : m_link->sessions().session(m_reference.sessionId);
    return listed ? listed : m_openedSummary;
}

std::optional<Line> SessionFollower::line() const {
    const std::optional<SessionSummary> listed = summary();
    return listed && m_link != nullptr ? m_link->line(listed->lineId) : std::nullopt;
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
    std::optional<SessionSummary> listed = summary();
    if (!listed) {
        return {};
    }
    // Following it hears of a change before the list does, which the runner sends at most once a second.
    if (m_state != SessionState::Unknown && !m_connection.expired()) {
        listed->state = m_state;
    }
    return SessionStatus(*listed);
}

int SessionFollower::turnSeconds() const {
    // This computer's clock can be a little behind the runner's.
    return m_turnStartedAt.isValid() ? static_cast<int>(std::max<qint64>(0, m_turnStartedAt.secsTo(QDateTime::currentDateTimeUtc()))) : -1;
}

SessionFollower::Activity SessionFollower::activity() const {
    if (m_connection.expired()) {
        return Activity::NoActivity;
    }
    if (m_state == SessionState::Running) {
        return Activity::Turn;
    }
    if (m_state != SessionState::Idle || m_background.isEmpty()) {
        return Activity::NoActivity;
    }
    return std::ranges::any_of(m_background, &BackgroundWork::isOwnTurn) ? Activity::OwnTurn : Activity::WaitingOnBackground;
}

QString SessionFollower::activityText() const {
    switch (activity()) {
    case Activity::OwnTurn:
        return tr("Working on its own…");
    case Activity::WaitingOnBackground:
        return m_background.size() == 1 ? tr("Waiting on “%1”, and continues when it’s done").arg(m_background.constFirst().name)
                                        : tr("Waiting on %1 background tasks, and continues when they’re done").arg(m_background.size());
    case Activity::Turn:
    case Activity::NoActivity:
        break;
    }
    return {};
}

QString SessionFollower::backgroundNames() const {
    QStringList names;
    for (const BackgroundWork& work : m_background) {
        names.append(work.name);
    }
    return names.join(u'\n');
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
