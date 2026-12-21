#include "Runners/ThisComputer/RunnerFiles.h"

#include <QCoreApplication>
#include <QDir>
#include <QDirIterator>
#include <QFile>
#include <QFileInfo>
#include <QStandardPaths>
#include <QTemporaryDir>

#include <cstdio>

namespace {

// Copies every file and folder under `source` into `destination`, which exists. Links are refused, since the
// runner's folder holds none, and following one could copy something from elsewhere.
bool copyTree(const QString& source, const QString& destination) {
    QDirIterator files(source, QDir::AllEntries | QDir::NoDotAndDotDot | QDir::Hidden | QDir::System, QDirIterator::Subdirectories);
    const QDir sourceFolder(source);
    while (files.hasNext()) {
        const QFileInfo entry = files.nextFileInfo();
        const QString target = destination + u'/' + sourceFolder.relativeFilePath(entry.filePath());
        if (entry.isSymLink()) {
            return false;
        }
        if (entry.isDir()) {
            if (!QDir().mkpath(target)) {
                return false;
            }
        } else if (!QDir().mkpath(QFileInfo(target).absolutePath()) || !QFile::copy(entry.filePath(), target)) {
            return false;
        }
    }
    return true;
}

} // namespace

QString RunnerFiles::bundledFolder() {
    const QString folder = QDir::cleanPath(QCoreApplication::applicationDirPath() + QStringLiteral("/../lib/trestle"));
    return QFileInfo(folder + QStringLiteral("/trestle")).isExecutable() ? folder : QString();
}

QString RunnerFiles::lastingFolder() {
    return QStandardPaths::writableLocation(QStandardPaths::GenericDataLocation) + QStringLiteral("/trestle/runner");
}

bool RunnerFiles::isAppImage() {
    return !qEnvironmentVariable("APPIMAGE").isEmpty();
}

std::optional<QString> RunnerFiles::copy(const QString& source, const QString& destination) {
    if (!QDir().mkpath(destination)) {
        return QCoreApplication::translate("RunnerFiles", "Trestle couldn’t make %1 for the runner.").arg(destination);
    }
    // In the destination, so each rename stays on one file system.
    QTemporaryDir stage(destination + QStringLiteral("/.update-XXXXXX"));
    QString failedCopy = QCoreApplication::translate("RunnerFiles", "Trestle couldn’t copy the runner to %1.").arg(destination);
    if (!stage.isValid() || !copyTree(source, stage.path() + QStringLiteral("/new"))) {
        return failedCopy;
    }
    const QString lines = destination + QStringLiteral("/lines");
    const QString oldLines = stage.path() + QStringLiteral("/old-lines");
    const bool hadLines = QFileInfo::exists(lines);
    if (hadLines && !QDir().rename(lines, oldLines)) {
        return failedCopy;
    }
    const auto restoreLines = [&] {
        if (hadLines) {
            QDir(lines).removeRecursively();
            QDir().rename(oldLines, lines);
        }
    };
    if (QFileInfo::exists(stage.path() + QStringLiteral("/new/lines")) &&
        !QDir().rename(stage.path() + QStringLiteral("/new/lines"), lines)) {
        restoreLines();
        return failedCopy;
    }
    // QFile::rename won't replace a file, and the old trestle may be running, so this renames over it.
    if (std::rename(QFile::encodeName(stage.path() + QStringLiteral("/new/trestle")).constData(),
                    QFile::encodeName(destination + QStringLiteral("/trestle")).constData()) != 0) {
        restoreLines();
        return failedCopy;
    }
    return std::nullopt;
}
