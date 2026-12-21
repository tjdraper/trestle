#include "Runners/ThisComputer/RunnerLeftBehind.h"

#include "Runners/RunnerLink.h"
#include "Runners/ThisComputer/LocalRunnerService.h"
#include "Runners/ThisComputer/RunnerFiles.h"
#include "Updates/Appcast.h"

#include <QCoro/QCoroFuture>
#include <QFileInfo>
#include <QLoggingCategory>
#include <QPointer>
#include <QtConcurrentRun>

#include <optional>
#include <utility>

namespace {

Q_LOGGING_CATEGORY(lcRunners, "trestle.runners")

} // namespace

RunnerLeftBehind::RunnerLeftBehind(LocalRunnerService& service, RunnerLink& local, QString appVersion, QObject* parent)
    : QObject(parent), m_service(service), m_local(local), m_appVersion(std::move(appVersion)) {
    connect(&m_local, &RunnerLink::statusChanged, this, &RunnerLeftBehind::evaluate);
    connect(&m_service, &LocalRunnerService::changed, this, &RunnerLeftBehind::evaluate);
}

void RunnerLeftBehind::dismissFailure() {
    if (m_progress == Progress::Failed) {
        m_progress = Progress::Idle;
        m_failure.clear();
        emit changed();
    }
}

void RunnerLeftBehind::evaluate() {
    if (m_progress == Progress::Restarting && m_local.isConnected() && !Appcast::isNewerRelease(m_appVersion, m_local.version())) {
        m_progress = Progress::Idle;
        emit changed();
    }
    const LocalRunnerService::Programs& programs = m_service.programs();
    // systemd names the binary by its real path, which differs from the copy's when a folder on the way is a link.
    const QString lasting = QFileInfo(programs.trestle).canonicalFilePath();
    if (m_hasTried || programs.copyFrom.isEmpty() || lasting.isEmpty() ||
        QFileInfo(m_service.loginProgram()).canonicalFilePath() != lasting || !m_local.isConnected() ||
        !Appcast::isNewerRelease(m_appVersion, m_local.version())) {
        return;
    }
    m_hasTried = true;
    update();
}

QCoro::Task<> RunnerLeftBehind::update() {
    const QPointer<RunnerLeftBehind> self(this);
    const LocalRunnerService::Programs programs = m_service.programs();
    qCInfo(lcRunners) << "This computer's runner is older than the app, so its files are being replaced";
    const std::optional<QString> copyFailure = co_await QtConcurrent::run(RunnerFiles::copy, programs.copyFrom, programs.copyTo);
    if (self.isNull()) {
        co_return;
    }
    const RunnerConnection::Ptr connection = m_local.connection();
    if (copyFailure || connection == nullptr) {
        qCWarning(lcRunners) << "Replacing the runner's files failed";
        m_progress = Progress::Failed;
        m_failure = copyFailure.value_or(tr("This computer’s runner stopped answering before it could restart."));
        emit changed();
        co_return;
    }
    const RunnerConnection::Answer answer = co_await connection->call(QStringLiteral("runner/restart"));
    if (self.isNull()) {
        co_return;
    }
    if (!answer.succeeded()) {
        qCWarning(lcRunners) << "The runner refused to restart";
        m_progress = Progress::Failed;
        m_failure = answer.failure().message;
        emit changed();
        co_return;
    }
    m_turnsRunning = answer.value().value(u"turnsRunning").toInt();
    qCInfo(lcRunners) << "Restarting the runner once its turns end; turns:" << m_turnsRunning;
    m_progress = Progress::Restarting;
    emit changed();
}
