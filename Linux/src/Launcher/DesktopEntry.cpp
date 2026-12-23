#include "Launcher/DesktopEntry.h"

#include <QHash>
#include <QList>

#include <algorithm>

namespace {

const QByteArray commandKey = "Exec=";
const QByteArray markKey = "X-Trestle-AppImage=";

QString escaped(const QString& value) {
    QString text = value;
    return text.replace(u'\\', QStringLiteral("\\\\"))
        .replace(u'\n', QStringLiteral("\\n"))
        .replace(u'\r', QStringLiteral("\\r"))
        .replace(u'\t', QStringLiteral("\\t"));
}

QString unescaped(const QString& value) {
    static const QHash<QChar, QChar> escapes{{u'n', u'\n'}, {u'r', u'\r'}, {u't', u'\t'}, {u's', u' '}};
    QString text;
    for (qsizetype index = 0; index < value.size(); ++index) {
        if (value.at(index) != u'\\' || index + 1 == value.size()) {
            text += value.at(index);
            continue;
        }
        ++index;
        const QChar letter = value.at(index);
        text += escapes.value(letter, letter);
    }
    return text;
}

// A path as a command's one word. A command is quoted first, then escaped as any other value is.
QString command(const QString& path) {
    static const QString reserved = QStringLiteral(" \t\n\r\"'\\><~|&;$*?#()`");
    QString word;
    for (const QChar letter : path) {
        if (letter == u'"' || letter == u'`' || letter == u'$' || letter == u'\\') {
            word += u'\\';
        } else if (letter == u'%') {
            word += u'%';
        }
        word += letter;
    }
    if (std::ranges::any_of(path, [](QChar letter) { return reserved.contains(letter); })) {
        word = u'"' + word + u'"';
    }
    return escaped(word);
}

} // namespace

QByteArray DesktopEntry::forAppImage(const QByteArray& carried, const QString& appImage) {
    QByteArray entry;
    for (const QByteArray& line : carried.trimmed().split('\n')) {
        entry += line.startsWith(commandKey) ? commandKey + command(appImage).toUtf8() : line;
        entry += '\n';
    }
    return entry + markKey + escaped(appImage).toUtf8() + '\n';
}

std::optional<QString> DesktopEntry::appImage(const QByteArray& entry) {
    for (const QByteArray& line : entry.split('\n')) {
        if (line.startsWith(markKey)) {
            return unescaped(QString::fromUtf8(line.sliced(markKey.size())));
        }
    }
    return std::nullopt;
}
