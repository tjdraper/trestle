#include <QGuiApplication>
#include <QIcon>
#include <QQmlApplicationEngine>
#include <QQuickStyle>

int main(int argc, char* argv[]) {
    const QGuiApplication app(argc, argv);
    QGuiApplication::setApplicationName(QStringLiteral("trestle"));
    QGuiApplication::setApplicationDisplayName(QStringLiteral("Trestle"));
    QGuiApplication::setApplicationVersion(QStringLiteral(TRESTLE_VERSION));
    // The Wayland app id and the .desktop file and icon it's matched with.
    QGuiApplication::setDesktopFileName(QStringLiteral("trestle"));
    QGuiApplication::setWindowIcon(QIcon(QStringLiteral(":/trestle.svg")));

    QQuickStyle::setStyle(QStringLiteral("Fusion"));
    QQmlApplicationEngine engine;
    QObject::connect(&engine, &QQmlApplicationEngine::objectCreationFailed, &app, [] { QCoreApplication::exit(1); }, Qt::QueuedConnection);
    engine.loadFromModule("Trestle", "Main");
    if (engine.rootObjects().isEmpty()) {
        return 1;
    }
    return QGuiApplication::exec();
}
