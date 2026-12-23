#pragma once

#include "Composer/MarkdownFormatting.h"
#include "Composer/MarkdownHighlighter.h"
#include "Composer/MarkdownQuote.h"

#include <QFont>
#include <QObject>
#include <QQuickTextDocument>
#include <QTextDocument>
#include <QVariantList>
#include <QtQmlIntegration>

// The text of a prompt being typed, with its undo history and highlighting. Its editor draws this
// document rather than one of its own, so the text outlasts the editor's view.
class PromptDocument : public QObject {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("A composer has one")

    // Where each complete code block starts and ends, for the editor to draw behind it.
    Q_PROPERTY(QVariantList codeBlocks READ codeBlocks NOTIFY codeBlocksChanged)
    // The same for each run of quoted lines.
    Q_PROPERTY(QVariantList quotes READ quotes NOTIFY quotesChanged)
    // The insertion point, as the editor reports it.
    Q_PROPERTY(int caret READ caret WRITE setCaret NOTIFY caretChanged)

public:
    explicit PromptDocument(QObject* parent = nullptr);

    // `font` is the editor's, which it gives only the document it made for itself.
    Q_INVOKABLE void attach(QQuickTextDocument* editor, const QFont& font);
    // The theme's roles, by name.
    Q_INVOKABLE void setColors(const QVariantMap& colors) { m_highlighter->setColors(colors); }
    void setMentions(const QSet<QString>& mentions) { m_highlighter->setMentions(mentions); }

    [[nodiscard]] const QTextDocument& document() const { return m_document; }
    [[nodiscard]] bool isEmpty() const { return m_document.isEmpty(); }
    // Whether it holds anything but spaces, without reading all of a long one.
    [[nodiscard]] bool hasPrompt() const;
    [[nodiscard]] QString text() const { return m_document.toPlainText(); }
    void clear();

    [[nodiscard]] int caret() const { return m_caret; }
    void setCaret(int caret);
    // Whether Return adds a line there rather than sending.
    [[nodiscard]] bool isInFence() const;
    [[nodiscard]] QVariantList codeBlocks() const;
    [[nodiscard]] QVariantList quotes() const;

    // Replaces a range as one edit, so Undo takes it back, and leaves the insertion point after it.
    void replace(int start, int length, const QString& replacement);
    // In place of what's selected in the editor.
    Q_INVOKABLE void insert(int selectionStart, int selectionEnd, const QString& text);
    // Types over what's selected when that makes smart punctuation: a quote turns curly, and hyphens turn
    // into a dash once something else follows them, except in code. Answers whether it typed anything.
    // Turning is an edit of its own, so Undo gives back what was typed.
    Q_INVOKABLE bool typeSmartly(int selectionStart, int selectionEnd, const QString& typed);
    void format(MarkdownFormatting::Style style, int selectionStart, int selectionEnd);

signals:
    void textChanged();
    void caretChanged();
    void codeBlocksChanged();
    void quotesChanged();
    // For the editor to select, or to put the insertion point at when both are the same.
    void selectionRequested(int start, int end);

private:
    [[nodiscard]] QVariantMap range(int firstLine, int lastLine) const;
    void edit(qsizetype start, qsizetype length, const QString& replacement);

    QTextDocument m_document;
    MarkdownHighlighter* m_highlighter;
    int m_caret = 0;
    bool m_hadCodeBlocks = false;
    QList<MarkdownQuote> m_quotes;
};
