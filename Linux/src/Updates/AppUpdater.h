#pragma once

#include "Updates/Appcast.h"

#include <QCoro/QCoroTask>
#include <QNetworkAccessManager>
#include <QObject>
#include <QTimer>
#include <QtQmlIntegration>

#include <optional>

class RunningCopy;

// Updates a copy running from an AppImage, the way Sparkle updates the Mac app: it checks the feed
// at launch and once a day, and an update waits among the notices until a person installs it, which
// replaces the AppImage and restarts it. The runner systemd runs is then the old copy's, so the
// restarted app replaces it (`RunnerLeftBehind`). A copy from a package manager, or built without
// the release's feed and key, never updates itself.
class AppUpdater : public QObject {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("The app has one")

    Q_PROPERTY(bool updatesItself READ updatesItself CONSTANT)
    Q_PROPERTY(QString currentVersion READ currentVersion CONSTANT)
    // The newest version found and not yet installed, or empty.
    Q_PROPERTY(QString waitingVersion READ waitingVersion NOTIFY changed)
    // What's new in it, in Markdown, or empty.
    Q_PROPERTY(QString waitingNotes READ waitingNotes NOTIFY changed)
    Q_PROPERTY(bool isChecking READ isChecking NOTIFY changed)
    Q_PROPERTY(bool isInstalling READ isInstalling NOTIFY changed)
    // Why the last install didn't happen, or empty.
    Q_PROPERTY(QString failure READ failure NOTIFY changed)

public:
    explicit AppUpdater(RunningCopy& runningCopy, QObject* parent = nullptr);

    // The running AppImage, or empty when this copy didn't start from one.
    [[nodiscard]] static QString appImagePath();
    [[nodiscard]] static QString currentVersion();
    [[nodiscard]] static bool updatesItself();

    [[nodiscard]] QString waitingVersion() const { return m_waiting ? m_waiting->version : QString(); }
    [[nodiscard]] QString waitingNotes() const { return m_waiting ? m_waiting->notes : QString(); }
    [[nodiscard]] bool isChecking() const { return m_isChecking; }
    [[nodiscard]] bool isInstalling() const { return m_isInstalling; }
    [[nodiscard]] QString failure() const { return m_failure; }

    // Checks now, then once a day.
    void start();
    // A person's check, which answers even when there's nothing new, as Sparkle's does.
    Q_INVOKABLE void checkNow();
    // Installs the waiting update and restarts into it.
    Q_INVOKABLE void install();

signals:
    void changed();
    // What a person's check found when there's nothing to install, or why it couldn't tell.
    void answered(const QString& message);

private:
    QCoro::Task<> check(bool isAskedFor);
    QCoro::Task<> installNow(Appcast::Item item);
    // Says why it couldn't, or nothing once the AppImage is replaced.
    QCoro::Task<std::optional<QString>> replaceAppImage(Appcast::Item item);
    void restart();

    RunningCopy& m_runningCopy;
    QNetworkAccessManager m_network;
    QTimer m_daily;
    std::optional<Appcast::Item> m_waiting;
    bool m_isChecking = false;
    bool m_isInstalling = false;
    QString m_failure;
};
