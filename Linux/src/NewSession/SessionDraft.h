#pragma once

#include "Runners/RunnersStore.h"
#include "Session/SessionFollower.h"

#include <QCoro/QCoroTask>
#include <QObject>
#include <QPointer>
#include <QVariantList>
#include <QtQmlIntegration>

// A session not started yet, in its tab: the runner, agent, and folder it'll run in. A harness keeps a
// session only once it has a prompt, so the composer's first send starts it, and the tab becomes the
// session's.
class SessionDraft : public QObject {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("A draft's tab has one")

    Q_PROPERTY(QList<RunnerLink*> runners READ runners NOTIFY changed)
    Q_PROPERTY(RunnerLink* link READ link NOTIFY changed)
    Q_PROPERTY(QString lineId READ lineId WRITE setLineId NOTIFY changed)
    Q_PROPERTY(QString folder READ folder WRITE setFolder NOTIFY changed)
    Q_PROPERTY(QString folderName READ folderName NOTIFY changed)
    Q_PROPERTY(QVariantList projects READ projects NOTIFY changed)

public:
    // Where the dashboard pointed when it was opened, either of which can be empty.
    SessionDraft(RunnersStore& runners, const QString& runnerId, QString folder, QObject* parent = nullptr);

    [[nodiscard]] QList<RunnerLink*> runners() const { return m_runners.links(); }
    // The chosen runner's, or null when it's gone.
    [[nodiscard]] RunnerLink* link() const;
    // Another runner has other agents and folders, so both start over.
    Q_INVOKABLE void chooseRunner(const QString& runnerId);
    [[nodiscard]] QString lineId() const { return m_lineId; }
    void setLineId(const QString& lineId);
    [[nodiscard]] QString folder() const { return m_folder; }
    void setFolder(const QString& folder);
    [[nodiscard]] QString folderName() const;
    // The runner's projects, most recently used first, each with its `name` and `path`.
    [[nodiscard]] QVariantList projects() const;

    // Whether the session has everything it needs to start but a prompt.
    [[nodiscard]] bool canStart() const;
    // The session to send the first prompt to, started the first time. It's kept when the rest of that
    // send fails, such as an attachment the runner refused, so sending again goes to it.
    [[nodiscard]] QCoro::Task<Outcome<SessionFollower*>> startSession();
    // The first prompt went out, so the tab becomes the session's.
    void sent();

signals:
    void changed();
    // Whoever hears this takes the follower.
    void started(SessionFollower* follower);

private:
    void followRunners();
    // A connected runner when the chosen one has stopped trying, and its first agent that can start a
    // session. A draft can open before any runner connects, so this runs again whenever one changes.
    void pickDefaults();
    void forgetStarted();

    RunnersStore& m_runners;
    QString m_runnerId;
    QString m_lineId;
    QString m_folder;
    QPointer<SessionFollower> m_started;
    bool m_isStarting = false;
};
