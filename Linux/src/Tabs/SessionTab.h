#pragma once

#include "NewSession/SessionDraft.h"
#include "Session/SessionFollower.h"
#include "Session/SessionReference.h"
#include "Session/SessionStatus.h"

#include <QObject>
#include <QPointer>
#include <QtQmlIntegration>

#include <memory>

// One tab: the dashboard, a session, or a session not started yet, which becomes the session's in
// place. It keeps what its view shows, so moving it to another window loses nothing.
class SessionTab : public QObject {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("SessionTabs makes these")

    Q_PROPERTY(QString key READ key NOTIFY changed)
    Q_PROPERTY(bool isDashboard READ isDashboard CONSTANT)
    Q_PROPERTY(SessionFollower* follower READ follower NOTIFY changed)
    Q_PROPERTY(SessionDraft* draft READ draft NOTIFY changed)
    Q_PROPERTY(QString title READ title NOTIFY changed)
    Q_PROPERTY(QString help READ help NOTIFY changed)
    Q_PROPERTY(SessionStatus status READ status NOTIFY changed)
    Q_PROPERTY(bool isSeen READ isSeen WRITE setSeen NOTIFY seenChanged)

public:
    static const QString dashboardKey;

    // The dashboard.
    explicit SessionTab(QObject* parent = nullptr);
    SessionTab(RunnersStore& runners, const SessionReference& reference, QObject* parent = nullptr);
    SessionTab(RunnersStore& runners, const QString& runnerId, const QString& folder, QObject* parent = nullptr);

    // Stays the same while the tab is open, except when a draft becomes a session.
    [[nodiscard]] QString key() const { return m_key; }
    [[nodiscard]] bool isDashboard() const { return m_key == dashboardKey; }
    [[nodiscard]] SessionFollower* follower() const { return m_follower; }
    [[nodiscard]] SessionDraft* draft() const { return m_draft; }
    [[nodiscard]] QString title() const;
    [[nodiscard]] QString help() const;
    [[nodiscard]] SessionStatus status() const { return m_follower == nullptr ? SessionStatus() : m_follower->status(); }

    // Whether a person looks at it: it's the selected tab of the window in front.
    [[nodiscard]] bool isSeen() const { return m_isSeen; }
    void setSeen(bool seen);

signals:
    void changed();
    void seenChanged();
    // The draft's session started, and its tab shows it now.
    void becameSession();

private:
    void showSession(RunnersStore& runners, const SessionReference& reference);

    QString m_key;
    SessionFollower* m_follower = nullptr;
    SessionDraft* m_draft = nullptr;
    bool m_isSeen = false;
};
