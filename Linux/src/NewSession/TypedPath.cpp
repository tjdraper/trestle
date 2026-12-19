#include "NewSession/TypedPath.h"

TypedPath TypedPath::read(const QString& typed) {
    if (typed == u"~") {
        return {.folder = QStringLiteral("~/"), .name = {}};
    }
    const qsizetype nameStart = typed.lastIndexOf(u'/') + 1;
    return {.folder = typed.left(nameStart), .name = typed.mid(nameStart)};
}

QStringList TypedPath::suggestions(const QStringList& names) const {
    QStringList starting;
    QStringList holding;
    for (const QString& each : names) {
        if (each.startsWith(u'.') && !name.startsWith(u'.')) {
            continue;
        }
        if (each.startsWith(name, Qt::CaseInsensitive)) {
            starting.append(each);
        } else if (each.contains(name, Qt::CaseInsensitive)) {
            holding.append(each);
        }
    }
    return starting + holding;
}

QString TypedPath::parentFolder(const QString& home) const {
    const QString full = expanded(folder, home);
    if (!name.isEmpty() || full == u"/" || !full.startsWith(u'/')) {
        return {};
    }
    return full.left(full.lastIndexOf(u'/', -2) + 1);
}

QString TypedPath::expanded(const QString& path, const QString& home) {
    const bool startsAtHome = path == u"~" || path.startsWith(QStringLiteral("~/"));
    return startsAtHome && !home.isEmpty() ? home + path.mid(1) : path;
}
