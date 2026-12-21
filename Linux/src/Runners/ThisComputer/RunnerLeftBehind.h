#pragma once

#include <QCoro/QCoroTask>
#include <QObject>
#include <QString>
#include <QtQmlIntegration>

class LocalRunnerService;
class RunnerLink;

// After an AppImage updates itself, the runner systemd runs is still the lasting copy of the old
// one's. When that runner answers with an older version than the app's, this copies the new
// runner's files over it and asks it to restart, once the turns under way end, without asking,
// since the person chose to update, as `RunnerLeftBehind` does on the Mac. A runner installed some
// other way, such as from a package or the tarball, is left to whatever installed it.
class RunnerLeftBehind : public QObject {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("The app has one")

    Q_PROPERTY(RunnerLeftBehind::Progress progress READ progress NOTIFY changed)
    Q_PROPERTY(int turnsRunning READ turnsRunning NOTIFY changed)
    Q_PROPERTY(QString failure READ failure NOTIFY changed)

public:
    enum class Progress : quint8 { Idle, Restarting, Failed };
    Q_ENUM(Progress)

    RunnerLeftBehind(LocalRunnerService& service, RunnerLink& local, QString appVersion, QObject* parent = nullptr);

    [[nodiscard]] Progress progress() const { return m_progress; }
    [[nodiscard]] int turnsRunning() const { return m_turnsRunning; }
    [[nodiscard]] QString failure() const { return m_failure; }

    Q_INVOKABLE void dismissFailure();

signals:
    void changed();

private:
    void evaluate();
    QCoro::Task<> update();

    LocalRunnerService& m_service;
    RunnerLink& m_local;
    QString m_appVersion;
    Progress m_progress = Progress::Idle;
    int m_turnsRunning = 0;
    QString m_failure;
    // Once a launch, so a copy or restart that failed isn't tried again and again.
    bool m_hasTried = false;
};
