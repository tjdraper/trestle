#include "Theme/OmarchyThemeWatcher.h"

#include <QDir>
#include <QFile>
#include <QFileInfo>

#include <utility>

namespace {
constexpr int debounceMilliseconds = 80;
}

OmarchyThemeWatcher::OmarchyThemeWatcher(QString currentDirectory, QObject* parent)
    : QObject(parent), m_directory(std::move(currentDirectory)) {
    m_debounce.setSingleShot(true);
    m_debounce.setInterval(debounceMilliseconds);
    connect(&m_watcher, &QFileSystemWatcher::directoryChanged, &m_debounce, qOverload<>(&QTimer::start));
    connect(&m_watcher, &QFileSystemWatcher::fileChanged, &m_debounce, qOverload<>(&QTimer::start));
    connect(&m_debounce, &QTimer::timeout, this, &OmarchyThemeWatcher::reload);
    reload();
}

QString OmarchyThemeWatcher::defaultDirectory() {
    return QDir::homePath() + QStringLiteral("/.local/state/omarchy/current");
}

void OmarchyThemeWatcher::reload() {
    const QStringList watched = m_watcher.files() + m_watcher.directories();
    if (!watched.isEmpty()) {
        m_watcher.removePaths(watched);
    }

    // A theme switch deletes `theme/` and renames a new folder into its place, which drops
    // every watch inside it, so the parents are watched too and the watch is re-armed after
    // each change. The nearest existing ancestor is watched so Omarchy appearing later is seen.
    QString ancestor = m_directory;
    while (!QFileInfo::exists(ancestor) && ancestor != QStringLiteral("/")) {
        ancestor = QFileInfo(ancestor).absolutePath();
    }
    const QString themeDirectory = m_directory + QStringLiteral("/theme");
    const QString colorsFile = themeDirectory + QStringLiteral("/colors.toml");
    QStringList candidates{ancestor, m_directory, themeDirectory, colorsFile};
    candidates.removeDuplicates();
    for (const QString& path : std::as_const(candidates)) {
        if (QFileInfo::exists(path)) {
            m_watcher.addPath(path);
        }
    }

    std::optional<QString> colors;
    QFile file(colorsFile);
    if (file.open(QIODevice::ReadOnly)) {
        colors = QString::fromUtf8(file.readAll());
    }
    if (colors != m_colors) {
        m_colors = std::move(colors);
        emit changed();
    }
}
