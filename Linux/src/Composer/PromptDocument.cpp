#include "Composer/PromptDocument.h"

#include <QQmlEngine>
#include <QTextBlock>
#include <QTextCursor>

#include <algorithm>

PromptDocument::PromptDocument(QObject* parent) : QObject(parent), m_highlighter(new MarkdownHighlighter(&m_document)) {
    QQmlEngine::setObjectOwnership(this, QQmlEngine::CppOwnership);
    // As an editor's own document has, so the text lines up with the placeholder.
    m_document.setDocumentMargin(0);
    // A document tells of its edits only once it has a layout, and the highlighter needs to hear of them
    // before an editor shows it.
    (void)m_document.documentLayout();
    connect(&m_document, &QTextDocument::contentsChanged, this, [this] {
        emit textChanged();
        const bool hasCodeBlocks = std::ranges::any_of(m_highlighter->fences(), &MarkdownFence::isComplete);
        if (hasCodeBlocks || m_hadCodeBlocks) {
            m_hadCodeBlocks = hasCodeBlocks;
            emit codeBlocksChanged();
        }
    });
}

void PromptDocument::attach(QQuickTextDocument* editor) {
    editor->setTextDocument(&m_document);
}

bool PromptDocument::hasPrompt() const {
    for (QTextBlock block = m_document.begin(); block.isValid(); block = block.next()) {
        if (block.length() > 1 && std::ranges::any_of(block.text(), [](QChar each) { return !each.isSpace(); })) {
            return true;
        }
    }
    return false;
}

void PromptDocument::clear() {
    m_document.clear();
    setCaret(0);
}

void PromptDocument::setCaret(int caret) {
    if (caret != m_caret) {
        m_caret = caret;
        emit caretChanged();
    }
}

bool PromptDocument::isInFence() const {
    return MarkdownFence::isInFence(m_document.findBlock(m_caret).blockNumber(), m_highlighter->fences());
}

QVariantList PromptDocument::codeBlocks() const {
    QVariantList blocks;
    for (const MarkdownFence& fence : m_highlighter->fences()) {
        if (fence.isComplete()) {
            const QTextBlock last = m_document.findBlockByNumber(fence.closer);
            blocks.append(QVariantMap{{QStringLiteral("start"), m_document.findBlockByNumber(fence.opener).position()},
                                      {QStringLiteral("end"), last.position() + last.length() - 1}});
        }
    }
    return blocks;
}

void PromptDocument::edit(qsizetype start, qsizetype length, const QString& replacement) {
    const qsizetype last = m_document.characterCount() - 1;
    QTextCursor cursor(&m_document);
    cursor.setPosition(static_cast<int>(std::clamp<qsizetype>(start, 0, last)));
    cursor.setPosition(static_cast<int>(std::clamp<qsizetype>(start + length, 0, last)), QTextCursor::KeepAnchor);
    cursor.insertText(replacement);
}

void PromptDocument::replace(int start, int length, const QString& replacement) {
    edit(start, length, replacement);
    const int end = start + static_cast<int>(replacement.size());
    emit selectionRequested(end, end);
}

void PromptDocument::insert(int selectionStart, int selectionEnd, const QString& text) {
    replace(selectionStart, selectionEnd - selectionStart, text);
}

void PromptDocument::format(MarkdownFormatting::Style style, int selectionStart, int selectionEnd) {
    const MarkdownFormatting::Edit change =
        MarkdownFormatting::edit(style, text(), {.start = selectionStart, .length = selectionEnd - selectionStart});
    edit(change.range.start, change.range.length, change.replacement);
    emit selectionRequested(static_cast<int>(change.selection.start), static_cast<int>(change.selection.end()));
}
