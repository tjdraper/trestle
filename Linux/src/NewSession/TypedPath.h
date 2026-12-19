#pragma once

#include <QString>
#include <QStringList>

// A path as it's typed: the folder up to its last `/`, whose folders are listed, and the start of a
// name in it, which filters them.
struct TypedPath {
    // Up to and including the last `/`, or empty while nothing has one.
    QString folder;
    QString name;

    [[nodiscard]] static TypedPath read(const QString& typed);
    // Names that start with what's typed first, then names that hold it, in the order given. Hidden
    // folders show only once a `.` is typed.
    [[nodiscard]] QStringList suggestions(const QStringList& names) const;
    // The folder above the typed one, once it's typed up to its last `/`, or empty.
    [[nodiscard]] QString parentFolder(const QString& home) const;
    // `~` is the runner's home folder, since the runner takes only absolute paths.
    [[nodiscard]] static QString expanded(const QString& path, const QString& home);
};
