#pragma once

#include "Protocol/RunnerConnection.h"
#include "Session/Transcript/SessionTranscript.h"

#include <QByteArray>
#include <QCoro/QCoroTask>
#include <QHash>
#include <QList>
#include <QObject>
#include <QPointer>

#include <functional>
#include <optional>
#include <variant>

class SessionFollower;

// Fetches what sessions opened at their end don't have yet, over one connection (spec §9, In pieces).
// It asks for one thing at a time, so a prompt or another session waits behind one piece at most, even
// on a slow link.
class SessionPieceLoader : public QObject {
    Q_OBJECT

public:
    // How much of a session's end to open it with. About a second on a 70 kB/s link.
    static constexpr int tail = 64 * 1024;

    // The connection's own, made the first time, which goes with it.
    [[nodiscard]] static SessionPieceLoader* on(const RunnerConnection::Ptr& connection);

    void add(SessionFollower* follower);
    // Looks again for something to fetch, unless it's already fetching.
    void wake();

private:
    struct Jump {
        QPointer<SessionFollower> follower;
        SessionTranscript::Target target;
        QString before;
    };
    struct Earlier {
        QPointer<SessionFollower> follower;
        SessionTranscript::Place place = SessionTranscript::Place::Newest;
        SessionTranscript::Request request;
    };
    struct Image {
        QPointer<SessionFollower> follower;
        QString imageId;
    };
    using Step = std::variant<Jump, Earlier, Image>;

    explicit SessionPieceLoader(RunnerConnection* connection) : QObject(connection), m_connection(connection) {}

    QCoro::Task<> run();
    // A jump, then a piece someone scrolled up to, then images about to show, then whatever is left of
    // each session, with the ones a person is looking at first.
    [[nodiscard]] std::optional<Step> next() const;
    [[nodiscard]] static std::optional<Step> earlier(SessionFollower& follower, SessionTranscript::Place place);
    QCoro::Task<> fetchJump(Jump step);
    QCoro::Task<> fetchEarlier(Earlier step);
    QCoro::Task<> fetchImage(Image step);
    // The piece answered, or none when there is none or the session was rearranged while it came.
    [[nodiscard]] std::optional<SessionPiece> take(const RunnerConnection::Answer& answer, const QPointer<SessionFollower>& follower,
                                                   int arrangement);

    RunnerConnection* m_connection;
    QList<QPointer<SessionFollower>> m_followers;
    // What has arrived of images still loading, since something more urgent can come between two parts
    // of one.
    QHash<QString, QByteArray> m_images;
    bool m_isRunning = false;
    // Nothing more can come over this connection. The next one gets its own loader.
    bool m_isStopped = false;
};
