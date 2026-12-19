#include "App/AppSession.h"

AppSession::AppSession(QSettings& settings)
    : m_runners(m_keyring, RunnerLink::local()), m_localRunner(LocalRunnerService::Programs::find()), m_firstRun(settings) {
    connect(&m_localRunner, &LocalRunnerService::installed, m_runners.local(), &RunnerLink::reconnect);
}

QCoro::Task<> AppSession::start() {
    co_await m_localRunner.check();
    co_await m_runners.start();
    const bool runsLocally = m_localRunner.state() == LocalRunnerService::State::On || m_runners.local()->isConnected();
    // A keyring that couldn't be read may hold runners, so it isn't taken for a new computer's.
    const bool hasPaired = m_runners.hasPaired() || !m_runners.loadFailure().isEmpty();
    if (m_firstRun.opensAtLaunch(runsLocally, hasPaired)) {
        m_firstRun.request();
    }
}
