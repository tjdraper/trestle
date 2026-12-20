#include "Composer/PromptCompletion.h"

#include <QJsonObject>
#include <QTextBlock>
#include <QUrl>

#include <algorithm>

std::optional<CompletionTrigger> CompletionTrigger::read(const QTextDocument& document, int caret) {
    const QTextBlock block = document.findBlock(caret);
    if (!block.isValid()) {
        return std::nullopt;
    }
    const QString line = block.text().first(caret - block.position());
    qsizetype start = line.size();
    while (start > 0 && !line.at(start - 1).isSpace()) {
        --start;
    }
    const QString word = line.sliced(start);
    const int position = block.position() + static_cast<int>(start);
    if (word.startsWith(u'/') && position == 0) {
        return CompletionTrigger{
            .kind = Kind::Command, .start = position, .length = static_cast<int>(word.size()), .query = word.sliced(1)};
    }
    if (word.startsWith(u'@')) {
        return CompletionTrigger{
            .kind = Kind::Mention, .start = position, .length = static_cast<int>(word.size()), .query = word.sliced(1)};
    }
    return std::nullopt;
}

QList<CompletionItem> CompletionItem::commands(const QList<SessionCommand>& commands, const QString& query) {
    QList<CompletionItem> starting;
    QList<CompletionItem> rest;
    for (const SessionCommand& command : commands) {
        if (!command.name.contains(query, Qt::CaseInsensitive)) {
            continue;
        }
        const CompletionItem item{.title = u'/' + command.name,
                                  .detail = command.description.simplified(),
                                  .symbol = {},
                                  .replacement = u'/' + command.name + u' ',
                                  .path = {}};
        (command.name.startsWith(query, Qt::CaseInsensitive) ? starting : rest).append(item);
    }
    return starting + rest;
}

QList<CompletionItem> CompletionItem::files(const QJsonArray& files) {
    QList<CompletionItem> items;
    for (const auto& value : files) {
        const QString path = value.toObject().value(u"path").toString();
        const bool isFolder = value.toObject().value(u"folder").toBool();
        if (path.isEmpty()) {
            continue;
        }
        items.append({.title = path.section(u'/', -1),
                      .detail = path.section(u'/', 0, -2),
                      .symbol = isFolder ? QStringLiteral("folder") : QStringLiteral("file"),
                      .replacement = u'@' + path + (isFolder ? u'/' : u' '),
                      .path = path});
    }
    return items;
}

namespace MentionedPrompt {

QString chosenPath(const QString& token, const QSet<QString>& mentions) {
    const QString path = token.size() > 1 && token.endsWith(u'/') ? token.chopped(1) : token;
    return mentions.contains(path) ? path : QString();
}

QJsonArray blocks(const QString& text, const QSet<QString>& mentions, const QString& folder) {
    QJsonArray blocks;
    QString pending;
    const auto flush = [&blocks, &pending] {
        if (!pending.isEmpty()) {
            blocks.append(QJsonObject{{QStringLiteral("type"), QStringLiteral("text")}, {QStringLiteral("text"), pending}});
            pending.clear();
        }
    };
    qsizetype from = 0;
    while (!mentions.isEmpty() && !folder.isEmpty()) {
        const qsizetype sign = text.indexOf(u'@', from);
        if (sign < 0) {
            break;
        }
        const auto* end = std::find_if(text.begin() + sign, text.end(), [](QChar each) { return each.isSpace(); });
        const QString token = text.sliced(sign + 1, end - text.begin() - sign - 1);
        const bool isAtStart = sign == 0 || text.at(sign - 1).isSpace();
        const QString path = isAtStart ? chosenPath(token, mentions) : QString();
        pending += QStringView(text).sliced(from, sign - from);
        if (path.isEmpty()) {
            pending += u'@' + token;
        } else {
            flush();
            blocks.append(QJsonObject{{QStringLiteral("type"), QStringLiteral("resource_link")},
                                      {QStringLiteral("uri"), QUrl::fromLocalFile(folder + u'/' + path).toString(QUrl::FullyEncoded)},
                                      {QStringLiteral("name"), path}});
        }
        from = end - text.begin();
    }
    pending += QStringView(text).sliced(from);
    flush();
    return blocks;
}

} // namespace MentionedPrompt
