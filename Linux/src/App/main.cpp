#include "App/AppSession.h"
#include "App/JournalLog.h"

#include <QGuiApplication>
#include <QIcon>
#include <QLoggingCategory>
#include <QQmlApplicationEngine>
#include <QQuickStyle>
#include <QSettings>
#include <QStandardPaths>

#include <memory>

namespace {

Q_LOGGING_CATEGORY(lcApp, "trestle.app")

QString settingsPath() {
    return QStandardPaths::writableLocation(QStandardPaths::GenericConfigLocation) + QStringLiteral("/trestle/trestle-app.conf");
}

} // namespace

int main(int argc, char* argv[]) {
    JournalLog::install();
    const QGuiApplication app(argc, argv);
    QGuiApplication::setApplicationName(QStringLiteral("trestle"));
    // No display name: Qt adds it to the end of every window title on Linux.
    QGuiApplication::setApplicationVersion(QStringLiteral(TRESTLE_VERSION));
    // The Wayland app id and the .desktop file and icon it's matched with.
    QGuiApplication::setDesktopFileName(QStringLiteral("trestle"));
    QGuiApplication::setWindowIcon(QIcon(QStringLiteral(":/trestle.svg")));

    QQuickStyle::setStyle(QStringLiteral("Fusion"));
    QSettings settings(settingsPath(), QSettings::IniFormat);
    AppSession session(settings);
    // Destroyed before the session its windows are bound to.
    auto engine = std::make_unique<QQmlApplicationEngine>();
    QObject::connect(
        engine.get(), &QQmlApplicationEngine::objectCreationFailed, &app, [] { QCoreApplication::exit(1); }, Qt::QueuedConnection);
    engine->setInitialProperties({{QStringLiteral("session"), QVariant::fromValue(&session)}});
    engine->loadFromModule("Trestle", "Main");
    if (engine->rootObjects().isEmpty()) {
        return 1;
    }
    session.start();
    qCInfo(lcApp) << "Started" << TRESTLE_VERSION << "on" << QGuiApplication::platformName();
    const int status = QGuiApplication::exec();
    engine.reset();
    return status;
}
