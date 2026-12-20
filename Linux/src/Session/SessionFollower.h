#pragma once

#include "Protocol/PersonRequests.h"
#include "Protocol/SessionInfo.h"
#include "Runners/RunnersStore.h"
#include "Session/SessionReference.h"
#include "Session/SessionStatus.h"
#include "Session/Transcript/SessionTranscript.h"

#include <QCoro/QCoroTask>
#include <QObject>
#include <QPointer>
#include <QSet>
#include <QtQmlIntegration>

#include <optional>

// A session a tab shows, followed for as long as the tab is open: across reconnects, and before its
// runner is there, such as while the app starts. It holds the session's state, its content for the
// transcript to draw, and the permission requests and forms waiting on a person. It's followed without
// opening it in its line until something is sent, so a terminal can still resume it.
class SessionFollower : public QObject {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("A session's tab has one")

    Q_PROPERTY(QString title READ title NOTIFY changed)
    Q_PROPERTY(QString location READ location NOTIFY changed)
    Q_PROPERTY(QString note READ note NOTIFY changed)
    Q_PROPERTY(QString sessionId READ sessionId CONSTANT)
    Q_PROPERTY(SessionFollower::Activity activity READ activity NOTIFY changed)
    Q_PROPERTY(QString activityText READ activityText NOTIFY changed)
    // A line for each thing the agent left running.
    Q_PROPERTY(QString backgroundNames READ backgroundNames NOTIFY changed)

public:
    // What the line above the composer says the agent is doing.
    enum class Activity : quint8 { NoActivity, Turn, OwnTurn, WaitingOnBackground };
    Q_ENUM(Activity)

    SessionFollower(RunnersStore& runners, SessionReference reference, QObject* parent = nullptr);
    // One a draft just started on `connection`, which follows it already, from its `session/new`
    // answer. Its content comes right after the answer, so this has to be made as the answer arrives.
    SessionFollower(RunnersStore& runners, SessionReference reference, const RunnerConnection::Ptr& connection,
                    const OpenedSession& started);
    ~SessionFollower() override;
    Q_DISABLE_COPY_MOVE(SessionFollower)

    [[nodiscard]] const SessionReference& reference() const { return m_reference; }
    [[nodiscard]] QString sessionId() const { return m_reference.sessionId; }
    // Its runner's, or null when this device isn't paired with it.
    [[nodiscard]] RunnerLink* link() const { return m_link; }
    // As its runner last listed it.
    [[nodiscard]] std::optional<SessionSummary> summary() const;
    // The line it runs in, as its runner last described it.
    [[nodiscard]] std::optional<Line> line() const;
    [[nodiscard]] QString title() const;
    [[nodiscard]] QString location() const;
    // The folder it runs in, or empty before its runner has listed it.
    [[nodiscard]] QString folder() const;
    [[nodiscard]] SessionStatus status() const;
    // Why its content isn't showing or up to date, or empty.
    [[nodiscard]] QString note() const;
    // Its content has arrived at least once.
    [[nodiscard]] bool isLoaded() const { return m_isLoaded; }
    // The runner doesn't have the session anymore.
    [[nodiscard]] bool isGone() const { return m_isGone; }

    [[nodiscard]] SessionState state() const { return m_state; }
    [[nodiscard]] bool isTurnRunning() const { return m_state == SessionState::Running || m_state == SessionState::WaitingOnPerson; }
    // How long the turn has run, or below 0 when the runner hasn't said when it started.
    Q_INVOKABLE [[nodiscard]] int turnSeconds() const;
    [[nodiscard]] Activity activity() const;
    [[nodiscard]] QString activityText() const;
    [[nodiscard]] QString backgroundNames() const;
    // While a terminal holds it: the terminal's turn has ended, so taking over may work.
    [[nodiscard]] bool canTakeOver() const { return m_canTakeOver; }
    // How many prompts wait for the turn to end.
    [[nodiscard]] int queued() const { return m_queued; }
    // The last turn, or a prompt, failed because the line needs a login.
    [[nodiscard]] bool needsLogin() const { return m_needsLogin; }
    [[nodiscard]] const SessionInfo& info() const { return m_info; }
    // Permission requests and forms waiting on a person, oldest first.
    [[nodiscard]] const QList<PersonRequest>& waiting() const { return m_waiting; }
    // Another device answered a request that was waiting here, in words, until `forgetAnswer`.
    [[nodiscard]] QString answeredElsewhere() const { return m_answeredElsewhere; }
    void forgetAnswer();

    // Whether a person looks at it. The runner counts it read only while one does (spec §9).
    void setReading(bool reading);
    [[nodiscard]] bool isReading() const { return m_isReading; }
    // Goes to the message a search matched, once it's there.
    void show(const QString& messageId);
    // The message to open at rather than the end, or empty. Taken once.
    [[nodiscard]] QString takeJump();

    // Opens it in its line, which sending needs, when it's only followed so far.
    [[nodiscard]] QCoro::Task<std::optional<Failure>> openInLine();
    [[nodiscard]] bool isOpenInLine() const { return m_isOpenInLine; }
    // The runner opened it in its line for another reason, such as taking it over.
    void openedInLine() { m_isOpenInLine = true; }
    // A change the line accepted, which not every line sends back as an update.
    void applied(const OptionChange& change);
    void promptFailed(const Failure& failure);
    void loginSucceeded();
    // Before answering, so the answer's resolution isn't reported as another device's.
    void willAnswer(const QString& requestId) { m_answering.insert(requestId); }
    void answerFailed(const QString& requestId, const Failure& failure);

    // What this device has of the session's content.
    [[nodiscard]] const SessionTranscript& transcript() const { return m_transcript; }
    [[nodiscard]] bool isCaughtUp() const { return m_isCaughtUp; }
    // Goes back to the session's end alone, for a page drawn from the start.
    void leaveJump() { m_transcript.leaveJump(); }
    // What the page needs next. Nothing more of the session loads until a page shows it.
    [[nodiscard]] const SessionWants& wants() const { return m_wants; }
    void setWants(const SessionWants& wants);
    void setHasPage();

    // For `SessionPieceLoader`: whether pieces can be asked for on this connection now.
    [[nodiscard]] bool takesPiecesOn(const RunnerConnection* connection) const;
    void receivePiece(const SessionPiece& piece, SessionTranscript::Place place);
    void receiveJump(const SessionPiece& piece);
    // The runner has no such message before what this device has.
    void jumpFailed();
    // As it does once it's sending the session again, so nothing more is asked for until it does.
    void piecesRefused();
    // None for an image the runner no longer has.
    void receiveImage(const QString& imageId, const std::optional<QByteArray>& data);

signals:
    void changed();
    void jumpRequested();
    void transcriptChanged(const SessionTranscript::Change& change);
    void imageReceived(const QString& imageId, const std::optional<QByteArray>& data);

private:
    void watchRunners();
    void findLink();
    void openIfConnected();
    QCoro::Task<std::optional<Failure>> open(RunnerLink::Ptr link);
    QCoro::Task<> sendReading(RunnerLink::Ptr link);
    // Starts again from what opening the session answered, since its content follows from the start.
    void begin(const OpenedSession& opened);
    void receive(const RunnerNotification::Any& notification);
    void receiveState(const RunnerNotification::SessionStateChanged& state);
    void receiveStanding(const TranscriptEvent& event);
    void learn(const QJsonObject& params);
    void ask(const PersonRequest& request);
    void resolve(const PersonAnswer& answer);
    void draw(const QString& method, const QString& position, const QJsonObject& params);
    void end();

    RunnersStore& m_runners;
    SessionReference m_reference;
    QPointer<RunnerLink> m_link;
    // The connection it's followed on, or none between connections.
    std::weak_ptr<RunnerConnection> m_connection;
    // From opening it, until its runner lists it.
    std::optional<SessionSummary> m_openedSummary;
    // The last event's, to follow again from after reconnecting.
    QString m_position;
    QString m_failure;
    bool m_isReading = false;
    // What the runner was last told, or none until it follows the session for this connection, which
    // refuses to be told before.
    std::optional<bool> m_toldReading;
    bool m_isOpenInLine = false;
    bool m_isLoaded = false;
    bool m_isGone = false;

    SessionState m_state = SessionState::Unknown;
    QDateTime m_turnStartedAt;
    bool m_canTakeOver = false;
    int m_queued = 0;
    // What the agent started that goes on after its turn and will wake it.
    QList<BackgroundWork> m_background;
    bool m_needsLogin = false;
    SessionInfo m_info;
    QList<PersonRequest> m_waiting;
    // Requests this device answered, so their resolution isn't reported as another device's.
    QSet<QString> m_answering;
    QString m_answeredElsewhere;

    SessionTranscript m_transcript;
    SessionWants m_wants;
    bool m_isCaughtUp = false;
    bool m_hasPage = false;
    bool m_refusedPieces = false;
};
