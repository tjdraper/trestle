#include "Runners/ThisComputer/LocalRunnerService.h"

#include <QCoreApplication>
#include <QCoro/QCoroProcess>
#include <QFileInfo>
#include <QLoggingCategory>
#include <QPointer>
#include <QProcess>
#include <QStandardPaths>

#include <memory>
#include <utility>

namespace {

Q_LOGGING_CATEGORY(lcRunners, "trestle.runners")

const QString unit = QStringLiteral("trestle-runner.service");

struct Finished {
    bool succeeded = false;
    QString output;
    QString error;
};

QCoro::Task<Finished> run(QString program, QStringList arguments) {
    const auto process = std::make_unique<QProcess>();
    process->setStandardInputFile(QProcess::nullDevice());
    co_await qCoro(process.get()).start(program, arguments);
    if (process->state() != QProcess::NotRunning) {
        co_await qCoro(process.get()).waitForFinished(std::chrono::milliseconds(-1));
    }
    co_return Finished{
        .succeeded =
            process->error() == QProcess::UnknownError && process->exitStatus() == QProcess::NormalExit && process->exitCode() == 0,
        .output = QString::fromUtf8(process->readAllStandardOutput()),
        .error = QString::fromUtf8(process->readAllStandardError()).trimmed(),
    };
}

// What `systemctl show` says of the unit. One that doesn't exist has no file state.
LocalRunnerService::State stateShown(const QString& output) {
    const QStringList lines = output.split(u'\n');
    if (!lines.contains(QStringLiteral("UnitFileState=enabled"))) {
        return LocalRunnerService::State::Off;
    }
    const bool isRunning = lines.contains(QStringLiteral("ActiveState=active")) ||
                           lines.contains(QStringLiteral("ActiveState=activating")) ||
                           lines.contains(QStringLiteral("ActiveState=reloading"));
    return isRunning ? LocalRunnerService::State::On : LocalRunnerService::State::Stopped;
}

} // namespace

LocalRunnerService::Programs LocalRunnerService::Programs::find() {
    const QString beside = QCoreApplication::applicationDirPath() + QStringLiteral("/trestle");
    return {
        .systemctl = QStandardPaths::findExecutable(QStringLiteral("systemctl")),
        .trestle = QFileInfo(beside).isExecutable() ? beside : QStandardPaths::findExecutable(QStringLiteral("trestle")),
    };
}

LocalRunnerService::LocalRunnerService(Programs programs, QObject* parent) : QObject(parent), m_programs(std::move(programs)) {}

void LocalRunnerService::refresh() {
    check();
}

QCoro::Task<> LocalRunnerService::check() {
    const QPointer<LocalRunnerService> self(this);
    State state = State::NoSystemd;
    if (!m_programs.systemctl.isEmpty()) {
        const QStringList arguments{QStringLiteral("--user"), QStringLiteral("show"), unit,
                                    QStringLiteral("--property=UnitFileState,ActiveState")};
        const Finished shown = co_await run(m_programs.systemctl, arguments);
        if (self.isNull()) {
            co_return;
        }
        if (shown.succeeded) {
            state = stateShown(shown.output);
        }
    }
    if ((state == State::Off || state == State::Stopped) && m_programs.trestle.isEmpty()) {
        state = State::MissingCommand;
    }
    if (state != m_state) {
        m_state = state;
        emit changed();
    }
}

void LocalRunnerService::install() {
    // Installing restarts a runner that's running, which would end the turns it has under way.
    if (!m_isInstalling && (m_state == State::Off || m_state == State::Stopped)) {
        runInstall();
    }
}

QCoro::Task<> LocalRunnerService::runInstall() {
    const QPointer<LocalRunnerService> self(this);
    m_isInstalling = true;
    m_failure.clear();
    emit changed();
    const QStringList arguments{QStringLiteral("runner"), QStringLiteral("install")};
    const Finished finished = co_await run(m_programs.trestle, arguments);
    if (self.isNull()) {
        co_return;
    }
    m_isInstalling = false;
    if (finished.succeeded) {
        qCInfo(lcRunners) << "Installed the runner at login";
    } else {
        qCWarning(lcRunners) << "Installing the runner failed";
        m_failure = finished.error.isEmpty() ? tr("The runner couldn’t be turned on.") : finished.error;
    }
    emit changed();
    co_await check();
    if (!self.isNull() && m_state == State::On) {
        emit installed();
    }
}

QString LocalRunnerService::summary() const {
    switch (m_state) {
    case State::Checking:
        return tr("Checking…");
    case State::Off:
        return tr("Sessions on this computer need the runner, which keeps them going while Trestle is closed.");
    case State::Stopped:
        return tr("It’s set up, but isn’t running now.");
    case State::On:
        return tr("On");
    case State::NoSystemd:
        return tr("The runner runs at login through systemd, which didn’t answer here. Run “trestle runner” in a terminal instead.");
    case State::MissingCommand:
        return tr("The trestle command, which is the runner, isn’t installed here. Install it, and come back.");
    }
    return {};
}
