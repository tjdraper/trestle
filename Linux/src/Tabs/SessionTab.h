#pragma once

#include "Composer/Composer.h"
#include "NewSession/SessionDraft.h"
#include "Session/Bar/SessionBar.h"
#include "Session/Files/SessionFiles.h"
#include "Session/SessionContext.h"
#include "Session/SessionFollower.h"
#include "Session/SessionReference.h"
#include "Session/SessionStatus.h"
#include "Session/Transcript/TranscriptBridge.h"

#include <QObject>
#include <QPointer>
#include <QtQmlIntegration>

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
    Q_PROPERTY(TranscriptBridge* transcript READ transcript NOTIFY changed)
    Q_PROPERTY(SessionBar* bar READ bar NOTIFY changed)
    Q_PROPERTY(SessionFiles* files READ files NOTIFY changed)
    // For a session and for a draft, whose composer the session it starts keeps.
    Q_PROPERTY(Composer* composer READ composer CONSTANT)
    Q_PROPERTY(QString title READ title NOTIFY changed)
    Q_PROPERTY(QString help READ help NOTIFY changed)
    Q_PROPERTY(SessionStatus status READ status NOTIFY changed)
    Q_PROPERTY(bool isSeen READ isSeen WRITE setSeen NOTIFY seenChanged)

public:
    static const QString dashboardKey;

    // The dashboard.
    explicit SessionTab(QObject* parent = nullptr);
    SessionTab(const SessionContext& context, const SessionReference& reference, QObject* parent = nullptr);
    SessionTab(const SessionContext& context, const DraftPlace& place, QObject* parent = nullptr);

    // Stays the same while the tab is open, except when a draft becomes a session.
    [[nodiscard]] QString key() const { return m_key; }
    [[nodiscard]] bool isDashboard() const { return m_key == dashboardKey; }
    [[nodiscard]] SessionFollower* follower() const { return m_follower; }
    [[nodiscard]] SessionDraft* draft() const { return m_draft; }
    [[nodiscard]] TranscriptBridge* transcript() const { return m_transcript; }
    [[nodiscard]] SessionBar* bar() const { return m_bar; }
    [[nodiscard]] SessionFiles* files() const { return m_files; }
    [[nodiscard]] Composer* composer() const { return m_composer; }
    [[nodiscard]] QString title() const;
    [[nodiscard]] QString help() const;
    [[nodiscard]] SessionStatus status() const { return m_follower == nullptr ? SessionStatus() : m_follower->status(); }

    // Where a new session like this one starts, with what its composer shows, such as a model chosen there
    // and not sent yet.
    [[nodiscard]] DraftPlace placeForAnother() const;

    // Whether a person looks at it: it's the selected tab of the window in front.
    [[nodiscard]] bool isSeen() const { return m_isSeen; }
    void setSeen(bool seen);

signals:
    void changed();
    void seenChanged();
    // The draft's session started, and its tab shows it now.
    void becameSession();
    // A person followed a link to another session.
    void sessionLinkOpened(const SessionLink& link);

private:
    // Takes the follower.
    void showSession(const SessionContext& context, SessionFollower* follower);

    QString m_key;
    SessionFollower* m_follower = nullptr;
    SessionDraft* m_draft = nullptr;
    SessionFiles* m_files = nullptr;
    TranscriptBridge* m_transcript = nullptr;
    SessionBar* m_bar = nullptr;
    Composer* m_composer = nullptr;
    bool m_isSeen = false;
};
