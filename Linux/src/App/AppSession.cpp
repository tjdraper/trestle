#include "App/AppSession.h"

#include <QClipboard>
#include <QGuiApplication>

AppSession::AppSession(QSettings& settings, RunningCopy& runningCopy, const QString& stateFolder, const QString& downloadsFolder)
    : m_runners(m_keyring, RunnerLink::local()), m_localRunner(LocalRunnerService::Programs::find()),
      m_runnerLeftBehind(m_localRunner, *m_runners.local(), QStringLiteral(TRESTLE_VERSION)), m_updater(runningCopy),
      m_launcher(LauncherEntry::Places::find(), settings),
      m_notices(m_runners, m_localRunner, m_runnerLeftBehind, m_launcher, settings, AppUpdater::updatesItself()), m_firstRun(settings),
      m_dashboard(m_runners, settings), m_commands(m_dashboard, [](const QString& text) { QGuiApplication::clipboard()->setText(text); }),
      m_sessionSettings(settings), m_downloads(downloadsFolder), m_quickLook(m_downloads),
      m_tabs({.runners = m_runners, .settings = m_sessionSettings, .downloads = m_downloads, .quickLook = m_quickLook},
             stateFolder + QStringLiteral("/open-windows.json")),
      m_palette(m_runners, m_tabs, stateFolder + QStringLiteral("/command-palette.json")),
      m_alerts(m_runners,
               [this](const SessionReference& reference) {
                   const SessionTab* tab = m_tabs.tab(reference.key());
                   return tab != nullptr && tab->isSeen();
               }),
      m_pushHolding(settings) {
    connect(&m_localRunner, &LocalRunnerService::installed, m_runners.local(), &RunnerLink::reconnect);
    connect(&m_transcriptSandbox, &TranscriptSandbox::changed, this,
            [this] { m_notices.setSandboxPartial(m_transcriptSandbox.isPartial()); });
    connect(&m_updater, &AppUpdater::changed, this, [this] {
        m_notices.setAppUpdate(
            {.waitingVersion = m_updater.waitingVersion(), .isInstalling = m_updater.isInstalling(), .failure = m_updater.failure()});
    });
    connect(&m_commands, &SessionCommands::openRequested, &m_tabs, &SessionTabs::open);
    connect(&m_alerts, &SessionAlerts::shown, &m_notifications, &DesktopNotifications::show);
    connect(&m_alerts, &SessionAlerts::withdrawn, &m_notifications, &DesktopNotifications::withdraw);
    connect(&m_notifications, &DesktopNotifications::chosen, &m_alerts, &SessionAlerts::choose);
    connect(&m_alerts, &SessionAlerts::sessionChosen, &m_tabs, &SessionTabs::openChosen);
    connect(&m_computerUse, &ComputerUse::changed, &m_pushHolding, &PushHolding::setInUse);
    connect(&m_pushHolding, &PushHolding::changed, &m_runners, &RunnersStore::setAtComputer);
    connect(&m_alerts, &SessionAlerts::formChosen, this, [this](const QString& runnerId, const QString& activationToken) {
        m_runners.choose(runnerId);
        emit settingsRequested(runnerId, activationToken);
    });
}

QCoro::Task<> AppSession::start() {
    m_tabs.restore();
    m_alerts.start();
    m_computerUse.start();
    m_updater.start();
    m_launcher.keepCurrent();
    co_await m_localRunner.check();
    co_await m_runners.start();
    const bool runsLocally = m_localRunner.state() == LocalRunnerService::State::On || m_runners.local()->isConnected();
    // A keyring that couldn't be read may hold runners, so it isn't taken for a new computer's.
    const bool hasPaired = m_runners.hasPaired() || !m_runners.loadFailure().isEmpty();
    if (m_firstRun.opensAtLaunch(runsLocally, hasPaired)) {
        m_firstRun.request();
    }
}

void AppSession::newSessionFromDashboard() {
    const SidebarPlace& place = m_dashboard.sidebar()->place();
    QString folder;
    for (RunnerLink* link : m_runners.links()) {
        if (place.isProject() && link->linkId() == place.runnerId) {
            folder = link->sessions().project(place.projectId).value_or(Project()).path;
        }
    }
    m_tabs.newSession({.runnerId = place.runnerId, .folder = folder, .lineId = {}, .options = {}});
}

void AppSession::newSessionLike(SessionTab* tab) {
    m_tabs.newSession(tab == nullptr ? DraftPlace() : tab->placeForAnother());
}

void AppSession::bringForward(QWindow* window, const QString& activationToken) {
    // Qt's Wayland plugin activates with this variable's token when there is one. X11 reads its
    // startup ID only as the app starts, so there the window manager decides.
    if (!activationToken.isEmpty() && QGuiApplication::platformName() == QStringLiteral("wayland")) {
        qputenv("XDG_ACTIVATION_TOKEN", activationToken.toUtf8());
    }
    window->show();
    window->raise();
    window->requestActivate();
}

void AppSession::showSettings(const QString& runnerId) {
    if (!runnerId.isEmpty()) {
        m_runners.choose(runnerId);
    }
    emit settingsRequested(runnerId, {});
}
