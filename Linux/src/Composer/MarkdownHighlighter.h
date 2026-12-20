#pragma once

#include "Composer/MarkdownFence.h"

#include <QColor>
#include <QSet>
#include <QStringList>
#include <QSyntaxHighlighter>
#include <QTimer>
#include <QVariantMap>

// Colors a prompt's Markdown as it's typed: headings, emphasis, code, lists, quotes, and links, with
// their markup in a fainter color. Only formats change, never the text, so what's sent is what was
// typed. Only the lines an edit touched are done again, and all of them when a code fence changes.
class MarkdownHighlighter : public QSyntaxHighlighter {
    Q_OBJECT

public:
    explicit MarkdownHighlighter(QTextDocument* document);

    // The theme's roles, by name.
    void setColors(const QVariantMap& colors);
    // The project paths chosen from the composer's list. Only these color as mentions, since only these
    // send as links to the files.
    void setMentions(const QSet<QString>& mentions);
    [[nodiscard]] const QList<MarkdownFence>& fences() const { return m_fences; }

protected:
    void highlightBlock(const QString& text) override;

private:
    void findFences();
    void highlightInline(const QString& text, int from);
    void highlightTokens(const QString& text);
    // Adds to whatever formats the range already has, so bold and italic combine.
    void add(qsizetype start, qsizetype length, const QTextCharFormat& added);
    void mark(qsizetype start, qsizetype length);
    [[nodiscard]] QTextCharFormat codeFormat() const;

    QList<MarkdownFence> m_fences;
    // The fence lines last highlighted, to tell whether an edit can change more than its own lines.
    QStringList m_fenceLines;
    QTimer m_highlightAll;
    QSet<QString> m_mentions;
    QColor m_secondary;
    QColor m_markup;
    QColor m_accent;
    QColor m_codeFill;
};
