#pragma once

#include "Session/SessionFollower.h"

#include <QElapsedTimer>
#include <QJsonObject>
#include <QObject>
#include <QSet>
#include <QTimer>

#include <optional>

// Keeps the transcript's page showing what its follower has: the last turn first when a session opens,
// then what's above it, and after that each change as it comes.
class TranscriptUpdates : public QObject {
    Q_OBJECT

public:
    explicit TranscriptUpdates(SessionFollower& follower, QObject* parent = nullptr);

    // The page doesn't show what it should yet: the session, or the place a person jumped to.
    [[nodiscard]] bool isWaiting() const { return m_isWaiting; }

    // A tab shows the page, which may not have loaded yet. Opening the session is timed from here.
    void pageTaken();
    // The page has loaded, with nothing in it.
    void pageLoaded();
    // The page's process ended, and it loads again. It draws everything at once then, since it won't
    // say it painted.
    void pageEnded();
    // The last turn is on screen: now what's above it, then whatever arrived meanwhile.
    void painted();

    void goTo(const SessionTranscript::Target& target);
    // A person went somewhere else before the place they jumped to had loaded.
    void cancelJump();
    void loadingRowIsNear(SessionWants::LoadingRow row);
    void imagesAreNear(const QStringList& imageIds);

signals:
    void waitingChanged();
    // A message for the page (`Transcript/README.md`).
    void send(const QJsonObject& message);

private:
    // Opening a session draws its last turn first, and the rest once that's on screen, since drawing
    // thousands of events would take most of the 300 ms it has to open in (§10 of the plan).
    enum class Stage : quint8 { Opening, AwaitingPaint, Open };

    void receive(const SessionTranscript::Change& change);
    void flush();
    void settle();
    // Asks the runner for the part of the session with the target when it hasn't loaded.
    [[nodiscard]] bool targetHasLoaded();
    void drawWhole();
    void sendPending();
    void sendEarlier(const QList<TranscriptEvent>& events, SessionTranscript::Place before, bool more);
    // Shows a part from further back at the message a person jumped to, or at its start.
    void sendJump(const QList<TranscriptEvent>& events, bool more, bool gap);
    void sendImage(const QString& imageId, const std::optional<QByteArray>& data);
    // In calls of so many events, drawn only after the last, so the page never shows part of them.
    // `holds` leaves them undrawn after that too.
    void sendEvents(const QString& type, const QList<TranscriptEvent>& events, const QJsonObject& fields = {}, bool holds = false);

    SessionFollower& m_follower;
    bool m_isWaiting = true;
    Stage m_stage = Stage::Opening;
    bool m_pageIsReady = false;
    // The page has nothing of the session, or an old version of it.
    bool m_needsWhole = true;
    // Changes since the page was last sent any.
    QList<SessionTranscript::Change> m_pending;
    // What comes above the last turn, for once that's on screen.
    std::optional<SessionTranscript::Earlier> m_aboveEnd;
    // Where to show the session next, rather than at its end.
    std::optional<SessionTranscript::Target> m_target;
    QSet<QString> m_sentImages;
    QTimer m_flush;
    QTimer m_paintWait;
    QElapsedTimer m_opening;
};
