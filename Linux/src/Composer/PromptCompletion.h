#pragma once

#include "Protocol/SessionOptions.h"

#include <QJsonArray>
#include <QObject>
#include <QSet>
#include <QString>
#include <QTextDocument>
#include <QtQmlIntegration>

#include <optional>

// What the person is completing at the insertion point: a slash command at the start of the prompt, or
// an @-mention of a project file after a space or at the start of a line.
struct CompletionTrigger {
    enum class Kind : quint8 { Command, Mention };

    Kind kind = Kind::Command;
    // The `/` or `@` and what follows it up to the insertion point.
    int start = 0;
    int length = 0;
    // What follows the `/` or `@`.
    QString query;

    [[nodiscard]] static std::optional<CompletionTrigger> read(const QTextDocument& document, int caret);

    bool operator==(const CompletionTrigger&) const = default;
};

// One choice in the list above the box: a command or a file.
class CompletionItem {
    Q_GADGET
    QML_VALUE_TYPE(completionItem)

    Q_PROPERTY(QString title MEMBER title)
    // The command's description, or the folder the file is in.
    Q_PROPERTY(QString detail MEMBER detail)
    // A symbol's name, or empty for a command.
    Q_PROPERTY(QString symbol MEMBER symbol)

public:
    QString title;
    QString detail;
    QString symbol;
    // The text that replaces the trigger. A folder leaves the list open to go on into it.
    QString replacement;
    // The project path of a file, which then sends as a link.
    QString path;

    // The commands whose names hold the query, those starting with it first.
    [[nodiscard]] static QList<CompletionItem> commands(const QList<SessionCommand>& commands, const QString& query);
    // From the answer to `files/search`.
    [[nodiscard]] static QList<CompletionItem> files(const QJsonArray& files);

    bool operator==(const CompletionItem&) const = default;
};

// The prompt as ACP content: each @-mention chosen from the list becomes a link to the file between the
// text around it, which the Claude adapter passes to Claude as its own @-mention.
namespace MentionedPrompt {

[[nodiscard]] QJsonArray blocks(const QString& text, const QSet<QString>& mentions, const QString& folder);
// The chosen path an @-mention's text names, or empty. A folder's mention may end in `/`.
[[nodiscard]] QString chosenPath(const QString& token, const QSet<QString>& mentions);

} // namespace MentionedPrompt
