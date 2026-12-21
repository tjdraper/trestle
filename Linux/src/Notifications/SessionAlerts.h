#pragma once

#include "Runners/RunnersStore.h"
#include "Session/SessionReference.h"
#include "Session/SessionStatus.h"

#include <QHash>
#include <QObject>
#include <QSet>
#include <QString>

#include <functional>
#include <variant>

// A notification when a session needs a person or finishes a turn while its tab isn't the one a person
// is looking at, and when a line asks a form outside any session (§12 of the plan), unless this device
// turned that kind off. Notifications are taken away once nothing needs anyone. Choosing one opens the
// session, or the runner's page in Settings for a form.
class SessionAlerts : public QObject {
    Q_OBJECT

public:
    // Whether a person is looking at the session's tab.
    using IsRead = std::function<bool(const SessionReference&)>;

    SessionAlerts(RunnersStore& runners, IsRead isRead, QObject* parent = nullptr);

    // Starts watching every runner, as they connect.
    void start();
    // A person chose the notification `key` names, with the token that lets a window come forward.
    void choose(const QString& key, const QString& activationToken);

signals:
    // A notification to show, in place of any `key` already shows.
    void shown(const QString& key, const QString& title, const QString& body);
    void withdrawn(const QString& key);
    void sessionChosen(const SessionReference& reference, const QString& activationToken);
    void formChosen(const QString& runnerId, const QString& activationToken);

private:
    struct Snapshot {
        QString title;
        SessionStatus status;
        bool isArchived = false;

        // As the dashboard's Needs You counts it.
        [[nodiscard]] bool needsYou() const { return !isArchived && status.needsYou(); }
    };
    struct FormTarget {
        QString runnerId;
    };
    using Target = std::variant<SessionReference, FormTarget>;

    void watch();
    void apply();
    void notifyAboutForm(RunnerLink* link, const QString& formId, const QString& lineName);
    void show(const QString& key, const Target& target, const QString& title, const QString& body);
    void withdraw(const QString& key);
    [[nodiscard]] static QString news(const SessionStatus& old, const SessionStatus& now, const NotificationChoices& choices);
    [[nodiscard]] static QString formKey(const QString& runnerId, const QString& formId);

    RunnersStore& m_runners;
    IsRead m_isRead;
    QSet<RunnerLink*> m_watched;
    // Each connected runner's sessions as last seen, to notify on a change. A runner that reconnects
    // starts over, so whatever changed while it was away doesn't arrive all at once.
    QHash<QString, QHash<QString, Snapshot>> m_known;
    // What each notification showing opens.
    QHash<QString, Target> m_targets;
};
