#pragma once

#include "Runners/RunnersStore.h"
#include "Session/SessionMessages.h"
#include "Session/SessionReference.h"
#include "Session/SessionStatus.h"

#include <QCoro/QCoroTask>
#include <QObject>
#include <QPointer>
#include <QtQmlIntegration>

#include <optional>

// A session a tab shows, followed for as long as the tab is open: across reconnects, and before its
// runner is there, such as while the app starts. It's followed without opening it in its line, so a
// terminal can still resume it.
class SessionFollower : public QObject {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("A session's tab has one")

    Q_PROPERTY(SessionMessages* messages READ messages CONSTANT)
    Q_PROPERTY(QString title READ title NOTIFY changed)
    Q_PROPERTY(QString location READ location NOTIFY changed)
    Q_PROPERTY(QString note READ note NOTIFY changed)
    Q_PROPERTY(bool isLoaded READ isLoaded NOTIFY changed)

public:
    SessionFollower(RunnersStore& runners, SessionReference reference, QObject* parent = nullptr);
    ~SessionFollower() override;
    Q_DISABLE_COPY_MOVE(SessionFollower)

    [[nodiscard]] SessionMessages* messages() { return &m_messages; }
    [[nodiscard]] const SessionReference& reference() const { return m_reference; }
    [[nodiscard]] QString title() const;
    [[nodiscard]] QString location() const;
    // The folder it runs in, or empty before its runner has listed it.
    [[nodiscard]] QString folder() const;
    [[nodiscard]] SessionStatus status() const;
    // Why its content isn't showing or up to date, or empty.
    [[nodiscard]] QString note() const;
    [[nodiscard]] bool isLoaded() const { return m_isLoaded; }
    // The runner doesn't have the session anymore.
    [[nodiscard]] bool isGone() const { return m_isGone; }

    // Whether a person looks at it. The runner counts it read only while one does (spec §9).
    void setReading(bool reading);
    // Goes to the message a search matched, once it's there.
    void show(const QString& messageId);
    // The row to go to as the session first shows, or -1 for its end. Taken once.
    Q_INVOKABLE int takeJump();

signals:
    void changed();
    void jumpRequested();

private:
    // As its runner last listed it.
    [[nodiscard]] std::optional<SessionSummary> summary() const;
    void findLink();
    void openIfConnected();
    QCoro::Task<> open(RunnerLink::Ptr link);
    QCoro::Task<> sendReading(RunnerLink::Ptr link);
    void receive(const RunnerNotification::Any& notification);
    void endIfDeleted(const RunnerNotification::SessionStateChanged& state);
    void end();

    RunnersStore& m_runners;
    SessionReference m_reference;
    QPointer<RunnerLink> m_link;
    // The connection it's followed on, or none between connections.
    std::weak_ptr<RunnerConnection> m_connection;
    SessionMessages m_messages;
    QString m_position;
    QString m_failure;
    bool m_isReading = false;
    // What the runner was last told, or none until it follows the session for this connection, which
    // refuses to be told before.
    std::optional<bool> m_toldReading;
    bool m_isLoaded = false;
    bool m_isGone = false;
};
