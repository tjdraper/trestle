#pragma once

#include "Runners/RunnersStore.h"
#include "Session/SessionReference.h"

#include <QCoro/QCoroTask>
#include <QObject>
#include <QVariantList>
#include <QtQmlIntegration>

// A session not started yet, in its tab: the runner, agent, and folder it'll run in, and its first
// prompt. A harness keeps a session only once it has a prompt, so sending that starts it, and the tab
// becomes the session's.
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
    Q_PROPERTY(QString prompt READ prompt WRITE setPrompt NOTIFY changed)
    Q_PROPERTY(bool canStart READ canStart NOTIFY changed)
    Q_PROPERTY(bool isStarting READ isStarting NOTIFY changed)
    Q_PROPERTY(QString failure READ failure NOTIFY changed)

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
    [[nodiscard]] QString prompt() const { return m_prompt; }
    void setPrompt(const QString& prompt);
    [[nodiscard]] bool canStart() const;
    [[nodiscard]] bool isStarting() const { return m_isStarting; }
    [[nodiscard]] QString failure() const { return m_failure; }

    // Starts the session and sends it the prompt.
    Q_INVOKABLE void start();

signals:
    void changed();
    void started(const SessionReference& reference);

private:
    void followRunners();
    // A connected runner when the chosen one has stopped trying, and its first agent that can start a
    // session. A draft can open before any runner connects, so this runs again whenever one changes.
    void pickDefaults();
    QCoro::Task<> send(RunnerLink::Ptr link);

    RunnersStore& m_runners;
    QString m_runnerId;
    QString m_lineId;
    QString m_folder;
    QString m_prompt;
    // The runner drops a prompt it has already had with this key, so sending it again after the
    // connection dropped can't send it twice (spec §9).
    QString m_promptKey;
    // The session the first try started, kept when sending the prompt failed, so trying again goes to
    // it.
    QString m_startedId;
    bool m_isStarting = false;
    QString m_failure;
};
