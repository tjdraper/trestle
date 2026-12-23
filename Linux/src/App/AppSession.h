#pragma once

#include "CommandPalette/CommandPalette.h"
#include "Dashboard/DashboardModel.h"
#include "Dashboard/SessionCommands.h"
#include "FirstRun/FirstRun.h"
#include "Launcher/LauncherEntry.h"
#include "Notices/NoticesStore.h"
#include "Notifications/ComputerUse.h"
#include "Notifications/DesktopNotifications.h"
#include "Notifications/PushHolding.h"
#include "Notifications/SessionAlerts.h"
#include "Pairing/DeviceKeyring.h"
#include "QuickLook/QuickLook.h"
#include "Runners/RunnersStore.h"
#include "Runners/ThisComputer/LocalRunnerService.h"
#include "Runners/ThisComputer/RunnerLeftBehind.h"
#include "Session/Files/FileDownloads.h"
#include "Session/SessionSettings.h"
#include "Session/Transcript/TranscriptSandbox.h"
#include "Tabs/SessionTabs.h"
#include "Updates/AppUpdater.h"

#include <QCoro/QCoroTask>
#include <QObject>
#include <QSettings>
#include <QWindow>
#include <QtQmlIntegration>

// What every window shares, from launch until the app quits.
class RunningCopy;

class AppSession : public QObject {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("main makes it")

    Q_PROPERTY(RunnersStore* runners READ runners CONSTANT)
    Q_PROPERTY(LocalRunnerService* localRunner READ localRunner CONSTANT)
    Q_PROPERTY(RunnerLeftBehind* runnerLeftBehind READ runnerLeftBehind CONSTANT)
    Q_PROPERTY(AppUpdater* updater READ updater CONSTANT)
    Q_PROPERTY(LauncherEntry* launcher READ launcher CONSTANT)
    Q_PROPERTY(NoticesStore* notices READ notices CONSTANT)
    Q_PROPERTY(TranscriptSandbox* transcriptSandbox READ transcriptSandbox CONSTANT)
    Q_PROPERTY(FirstRun* firstRun READ firstRun CONSTANT)
    Q_PROPERTY(DashboardModel* dashboard READ dashboard CONSTANT)
    Q_PROPERTY(SessionCommands* commands READ commands CONSTANT)
    Q_PROPERTY(SessionSettings* sessionSettings READ sessionSettings CONSTANT)
    Q_PROPERTY(PushHolding* pushHolding READ pushHolding CONSTANT)
    Q_PROPERTY(FileDownloads* downloads READ downloads CONSTANT)
    Q_PROPERTY(QuickLook* quickLook READ quickLook CONSTANT)
    Q_PROPERTY(SessionTabs* tabs READ tabs CONSTANT)
    Q_PROPERTY(CommandPalette* palette READ palette CONSTANT)

public:
    // `stateFolder` holds what the app remembers between launches, such as its open windows, and
    // `downloadsFolder` the files it reads from runners for a person.
    AppSession(QSettings& settings, RunningCopy& runningCopy, const QString& stateFolder, const QString& downloadsFolder);

    // Brings back the windows, connects to every runner, and opens the first run when it's needed.
    QCoro::Task<> start();

    // A draft tab where the dashboard points.
    Q_INVOKABLE void newSessionFromDashboard();
    // A draft tab with another tab's runner, folder, agent, model, effort, and mode.
    Q_INVOKABLE void newSessionLike(SessionTab* tab);
    // With the token a later launch was given, which on Wayland is the only way GNOME and KDE raise a
    // window rather than flash it.
    Q_INVOKABLE static void bringForward(QWindow* window, const QString& activationToken = {});
    // The runner's page in the settings window.
    Q_INVOKABLE void showSettings(const QString& runnerId = {});

    [[nodiscard]] RunnersStore* runners() { return &m_runners; }
    [[nodiscard]] LocalRunnerService* localRunner() { return &m_localRunner; }
    [[nodiscard]] RunnerLeftBehind* runnerLeftBehind() { return &m_runnerLeftBehind; }
    [[nodiscard]] AppUpdater* updater() { return &m_updater; }
    [[nodiscard]] LauncherEntry* launcher() { return &m_launcher; }
    [[nodiscard]] NoticesStore* notices() { return &m_notices; }
    [[nodiscard]] TranscriptSandbox* transcriptSandbox() { return &m_transcriptSandbox; }
    [[nodiscard]] FirstRun* firstRun() { return &m_firstRun; }
    [[nodiscard]] DashboardModel* dashboard() { return &m_dashboard; }
    [[nodiscard]] SessionCommands* commands() { return &m_commands; }
    [[nodiscard]] SessionSettings* sessionSettings() { return &m_sessionSettings; }
    [[nodiscard]] PushHolding* pushHolding() { return &m_pushHolding; }
    [[nodiscard]] FileDownloads* downloads() { return &m_downloads; }
    [[nodiscard]] QuickLook* quickLook() { return &m_quickLook; }
    [[nodiscard]] SessionTabs* tabs() { return &m_tabs; }
    [[nodiscard]] CommandPalette* palette() { return &m_palette; }

signals:
    // `runnerId` is empty for whichever page Settings last showed.
    void settingsRequested(const QString& runnerId, const QString& activationToken);

private:
    SecretServiceKeyring m_keyring;
    RunnersStore m_runners;
    LocalRunnerService m_localRunner;
    RunnerLeftBehind m_runnerLeftBehind;
    AppUpdater m_updater;
    LauncherEntry m_launcher;
    NoticesStore m_notices;
    TranscriptSandbox m_transcriptSandbox;
    FirstRun m_firstRun;
    DashboardModel m_dashboard;
    SessionCommands m_commands;
    SessionSettings m_sessionSettings;
    FileDownloads m_downloads;
    QuickLook m_quickLook;
    SessionTabs m_tabs;
    CommandPalette m_palette;
    DesktopNotifications m_notifications;
    SessionAlerts m_alerts;
    PushHolding m_pushHolding;
    ComputerUse m_computerUse;
};
