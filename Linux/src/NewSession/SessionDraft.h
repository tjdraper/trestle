#pragma once

#include "NewSession/Choice.h"
#include "NewSession/DraftPlace.h"
#include "Runners/RunnersStore.h"
#include "Session/SessionFollower.h"

#include <QCoro/QCoroTask>
#include <QObject>
#include <QPointer>
#include <QtQmlIntegration>

// A session not started yet, in its tab: the runner, agent, and folder it'll run in. A harness keeps a
// session only once it has a prompt, so the composer's first send starts it, and the tab becomes the
// session's.
class SessionDraft : public QObject {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("A draft's tab has one")

    Q_PROPERTY(RunnerLink* link READ link NOTIFY changed)
    Q_PROPERTY(QString lineId READ lineId WRITE setLineId NOTIFY changed)
    Q_PROPERTY(QString folder READ folder WRITE setFolder NOTIFY changed)
    Q_PROPERTY(QList<Choice> runnerChoices READ runnerChoices NOTIFY changed)
    Q_PROPERTY(QList<Choice> agentChoices READ agentChoices NOTIFY changed)
    Q_PROPERTY(QList<Choice> folderChoices READ folderChoices NOTIFY changed)

public:
    SessionDraft(RunnersStore& runners, const DraftPlace& place, QObject* parent = nullptr);

    // The chosen runner's, or null when it's gone.
    [[nodiscard]] RunnerLink* link() const;
    // Another runner has other agents and folders, so both start over.
    Q_INVOKABLE void chooseRunner(const QString& runnerId);
    [[nodiscard]] QString lineId() const { return m_lineId; }
    void setLineId(const QString& lineId);
    [[nodiscard]] QString folder() const { return m_folder; }
    void setFolder(const QString& folder);
    [[nodiscard]] QList<Choice> runnerChoices() const;
    [[nodiscard]] QList<Choice> agentChoices() const;
    // The runner's projects, most recent first, after the chosen folder when it isn't one of them.
    [[nodiscard]] QList<Choice> folderChoices() const;

    // What the composer shows before the session starts: what the agent offers a new session, with what
    // the first send will change.
    [[nodiscard]] SessionOptions options() const;
    // The model, effort, and mode chosen here or taken from the session this one was opened from.
    [[nodiscard]] const QList<OptionChange>& held() const { return m_held; }
    void hold(const OptionChange& change);
    void forgetHeld(const QList<OptionChange>& applied);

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
    // Another agent has other models and modes, even one of the same name on another runner.
    void useLine(const QString& lineId);
    void forgetStarted();

    RunnersStore& m_runners;
    QString m_runnerId;
    QString m_lineId;
    QString m_folder;
    // The options of the session this one was opened from.
    SessionOptions m_inherited;
    QList<OptionChange> m_held;
    QPointer<SessionFollower> m_started;
    bool m_isStarting = false;
};
