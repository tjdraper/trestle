#include "Session/Transcript/SessionPieceLoader.h"

#include "Session/SessionFollower.h"

#include <QCoro/QCoroFuture>
#include <QLoggingCategory>

#include <algorithm>

namespace {

Q_LOGGING_CATEGORY(lcPieces, "trestle.pieces")

constexpr int pieceSize = 128 * 1024;
// Less for a place someone waits to see.
constexpr int jumpSize = 64 * 1024;
// Base64 makes it a piece's size again.
constexpr int imagePartSize = 96 * 1024;

} // namespace

SessionPieceLoader* SessionPieceLoader::on(const RunnerConnection::Ptr& connection) {
    if (auto* loader = connection->findChild<SessionPieceLoader*>(Qt::FindDirectChildrenOnly)) {
        return loader;
    }
    return new SessionPieceLoader(connection.get());
}

void SessionPieceLoader::add(SessionFollower* follower) {
    m_followers.removeIf([follower](const QPointer<SessionFollower>& each) { return each.isNull() || each == follower; });
    m_followers.append(follower);
    wake();
}

void SessionPieceLoader::wake() {
    // From the event loop, so a follower in the middle of a change finishes it first.
    QMetaObject::invokeMethod(
        this,
        [this] {
            if (!m_isRunning && !m_isStopped) {
                run();
            }
        },
        Qt::QueuedConnection);
}

QCoro::Task<> SessionPieceLoader::run() {
    // Keeps the connection, and this with it, until what it waits for is answered.
    const RunnerConnection::Ptr connection = m_connection->shared_from_this();
    m_isRunning = true;
    while (!m_isStopped && !connection->isClosed()) {
        const std::optional<Step> step = next();
        if (!step) {
            break;
        }
        if (const auto* jump = std::get_if<Jump>(&*step)) {
            co_await fetchJump(*jump);
        } else if (const auto* earlier = std::get_if<Earlier>(&*step)) {
            co_await fetchEarlier(*earlier);
        } else if (const auto* image = std::get_if<Image>(&*step)) {
            co_await fetchImage(*image);
        }
    }
    m_isRunning = false;
}

std::optional<SessionPieceLoader::Step> SessionPieceLoader::earlier(SessionFollower& follower, SessionTranscript::Place place) {
    const std::optional<SessionTranscript::Request> request = follower.transcript().request(place);
    return request ? std::optional<Step>(Earlier{.follower = &follower, .place = place, .request = *request}) : std::nullopt;
}

std::optional<SessionPieceLoader::Step> SessionPieceLoader::next() const {
    using Place = SessionTranscript::Place;
    QList<SessionFollower*> ready;
    for (const QPointer<SessionFollower>& follower : m_followers) {
        if (!follower.isNull() && follower->takesPiecesOn(m_connection)) {
            ready.append(follower);
        }
    }
    std::ranges::stable_partition(ready, &SessionFollower::isReading);
    const auto first = [&ready](const auto& step) -> std::optional<Step> {
        for (SessionFollower* follower : ready) {
            if (const std::optional<Step> found = step(*follower)) {
                return found;
            }
        }
        return std::nullopt;
    };
    std::optional<Step> found = first([](SessionFollower& follower) -> std::optional<Step> {
        const QString& before = follower.transcript().newest().earlier;
        if (!follower.wants().jump || before.isEmpty()) {
            return std::nullopt;
        }
        return Jump{.follower = &follower, .target = *follower.wants().jump, .before = before};
    });
    if (!found) {
        found = first([](SessionFollower& follower) -> std::optional<Step> {
            switch (follower.wants().loadingRow) {
            case SessionWants::LoadingRow::Top:
                return earlier(follower, follower.transcript().jumpedTo() ? Place::JumpedTo : Place::Newest);
            case SessionWants::LoadingRow::Gap:
                return earlier(follower, Place::Newest);
            case SessionWants::LoadingRow::None:
                break;
            }
            return std::nullopt;
        });
    }
    if (!found) {
        found = first([](SessionFollower& follower) -> std::optional<Step> {
            const QStringList& images = follower.wants().images;
            return images.isEmpty() ? std::nullopt : std::optional<Step>(Image{.follower = &follower, .imageId = images.constFirst()});
        });
    }
    if (!found) {
        found = first([](SessionFollower& follower) {
            const std::optional<Step> newest = earlier(follower, Place::Newest);
            return newest ? newest : earlier(follower, Place::JumpedTo);
        });
    }
    return found;
}

std::optional<SessionPiece> SessionPieceLoader::take(const RunnerConnection::Answer& answer, const QPointer<SessionFollower>& follower,
                                                     int arrangement) {
    if (!answer.succeeded() && answer.failure().kind != Failure::Kind::Refused) {
        m_isStopped = true;
        return std::nullopt;
    }
    if (follower.isNull() || follower->transcript().arrangement() != arrangement) {
        return std::nullopt;
    }
    if (answer.succeeded()) {
        std::optional<SessionPiece> piece = SessionPiece::read(answer.value());
        // A runner that answers with something else, or with nothing new, would be asked forever.
        if (!piece) {
            follower->piecesRefused();
        }
        return piece;
    }
    if (answer.failure().data.toObject().value(u"kind").toString() == u"message") {
        follower->jumpFailed();
    } else {
        qCInfo(lcPieces) << "A runner refused a piece of a session:" << answer.failure().code;
        follower->piecesRefused();
    }
    return std::nullopt;
}

QCoro::Task<> SessionPieceLoader::fetchJump(Jump step) {
    const int arrangement = step.follower->transcript().arrangement();
    QJsonObject params{{QStringLiteral("sessionId"), step.follower->sessionId()},
                       {QStringLiteral("before"), step.before},
                       {QStringLiteral("limit"), jumpSize}};
    if (!step.target.messageId.isEmpty()) {
        params.insert(u"messageId", step.target.messageId);
    }
    const RunnerConnection::Answer answer = co_await m_connection->call(QStringLiteral("session/part"), params);
    const std::optional<SessionPiece> piece = take(answer, step.follower, arrangement);
    if (piece && step.follower->wants().jump == step.target) {
        step.follower->receiveJump(*piece);
    }
}

QCoro::Task<> SessionPieceLoader::fetchEarlier(Earlier step) {
    const int arrangement = step.follower->transcript().arrangement();
    QJsonObject params{{QStringLiteral("sessionId"), step.follower->sessionId()},
                       {QStringLiteral("before"), step.request.before},
                       {QStringLiteral("limit"), pieceSize}};
    if (!step.request.after.isEmpty()) {
        params.insert(u"after", step.request.after);
    }
    const RunnerConnection::Answer answer = co_await m_connection->call(QStringLiteral("session/earlier"), params);
    if (const std::optional<SessionPiece> piece = take(answer, step.follower, arrangement)) {
        step.follower->receivePiece(*piece, step.place);
    }
}

QCoro::Task<> SessionPieceLoader::fetchImage(Image step) {
    const QString key = step.follower->sessionId() + u' ' + step.imageId;
    const QJsonObject params{{QStringLiteral("sessionId"), step.follower->sessionId()},
                             {QStringLiteral("imageId"), step.imageId},
                             {QStringLiteral("offset"), m_images.value(key).size()},
                             {QStringLiteral("limit"), imagePartSize}};
    const RunnerConnection::Answer answer = co_await m_connection->call(QStringLiteral("session/image"), params);
    if (!answer.succeeded() && answer.failure().kind != Failure::Kind::Refused) {
        m_isStopped = true;
        co_return;
    }
    const QByteArray part = answer.succeeded() ? QByteArray::fromBase64(answer.value().value(u"data").toString().toLatin1()) : QByteArray();
    if (part.isEmpty()) {
        m_images.remove(key);
        if (!step.follower.isNull()) {
            step.follower->receiveImage(step.imageId, std::nullopt);
        }
        co_return;
    }
    QByteArray& data = m_images[key];
    data += part;
    if (data.size() >= answer.value().value(u"size").toInteger()) {
        const QByteArray whole = m_images.take(key);
        if (!step.follower.isNull()) {
            step.follower->receiveImage(step.imageId, whole);
        }
    }
}
