#include "Session/Files/ShowInFiles.h"

#include <QDBusConnection>
#include <QDBusMessage>
#include <QDBusPendingCallWatcher>
#include <QDesktopServices>
#include <QFileInfo>
#include <QLoggingCategory>
#include <QUrl>

namespace {

Q_LOGGING_CATEGORY(lcShowInFiles, "trestle.files")

} // namespace

namespace ShowInFiles {

void show(const QString& path) {
    const QString folder = QFileInfo(path).absolutePath();
    QDBusMessage call =
        QDBusMessage::createMethodCall(QStringLiteral("org.freedesktop.FileManager1"), QStringLiteral("/org/freedesktop/FileManager1"),
                                       QStringLiteral("org.freedesktop.FileManager1"), QStringLiteral("ShowItems"));
    call << QStringList{QUrl::fromLocalFile(path).toString()} << QString();
    auto* watcher = new QDBusPendingCallWatcher(QDBusConnection::sessionBus().asyncCall(call));
    QObject::connect(watcher, &QDBusPendingCallWatcher::finished, watcher, [watcher, folder] {
        watcher->deleteLater();
        if (!watcher->isError()) {
            return;
        }
        qCInfo(lcShowInFiles) << "No file manager answered ShowItems, so opening the folder";
        QDesktopServices::openUrl(QUrl::fromLocalFile(folder));
    });
}

} // namespace ShowInFiles
