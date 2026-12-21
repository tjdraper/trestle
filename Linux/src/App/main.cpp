#include "App/AppSession.h"
#include "App/JournalLog.h"
#include "App/RunningCopy.h"
#include "Session/Transcript/TranscriptSource.h"

#include <QGuiApplication>
#include <QIcon>
#include <QLoggingCategory>
#include <QQmlApplicationEngine>
#include <QQuickStyle>
#include <QSettings>
#include <QStandardPaths>
#include <QtWebEngineQuick>

#include <cstdio>
#include <memory>

namespace {

Q_LOGGING_CATEGORY(lcApp, "trestle.app")

QString settingsPath() {
    return QStandardPaths::writableLocation(QStandardPaths::GenericConfigLocation) + QStringLiteral("/trestle/trestle-app.conf");
}

QString stateFolder() {
    return QStandardPaths::writableLocation(QStandardPaths::GenericStateLocation) + QStringLiteral("/trestle-app");
}

QString downloadsFolder() {
    return QStandardPaths::writableLocation(QStandardPaths::GenericCacheLocation) + QStringLiteral("/trestle-app/downloads");
}

} // namespace

int main(int argc, char* argv[]) {
    JournalLog::install();
    // Before Qt starts, which takes it out of the environment.
    const QString activationToken = RunningCopy::activationToken();
    TranscriptSource::registerScheme();
    QtWebEngineQuick::initialize();
    const QGuiApplication app(argc, argv);
    QGuiApplication::setApplicationName(QStringLiteral("trestle"));
    // No display name: Qt adds it to the end of every window title on Linux.
    QGuiApplication::setApplicationVersion(QStringLiteral(TRESTLE_VERSION));
    // The Wayland app id and the .desktop file and icon it's matched with.
    QGuiApplication::setDesktopFileName(QStringLiteral("trestle"));
    QGuiApplication::setWindowIcon(QIcon(QStringLiteral(":/trestle.svg")));

    RunningCopy runningCopy(RunningCopy::defaultDirectory());
    if (!runningCopy.claim()) {
        if (runningCopy.handOff(activationToken)) {
            return 0;
        }
        qCCritical(lcApp) << "Another copy is running but didn't answer";
        std::fputs("Trestle is already running but didn't answer. Quit it and try again.\n", stderr);
        return 1;
    }

    QQuickStyle::setStyle(QStringLiteral("Fusion"));
    QSettings settings(settingsPath(), QSettings::IniFormat);
    AppSession session(settings, runningCopy, stateFolder(), downloadsFolder());
    // Destroyed before the session its windows are bound to.
    auto engine = std::make_unique<QQmlApplicationEngine>();
    QObject::connect(
        engine.get(), &QQmlApplicationEngine::objectCreationFailed, &app, [] { QCoreApplication::exit(1); }, Qt::QueuedConnection);
    engine->setInitialProperties({{QStringLiteral("session"), QVariant::fromValue(&session)}});
    engine->loadFromModule("Trestle", "Main");
    if (engine->rootObjects().isEmpty()) {
        return 1;
    }
    QObject::connect(&runningCopy, &RunningCopy::launched, session.tabs(), &SessionTabs::bringForward);
    session.start();
    qCInfo(lcApp) << "Started" << TRESTLE_VERSION << "on" << QGuiApplication::platformName();
    const int status = QGuiApplication::exec();
    engine.reset();
    return status;
}
