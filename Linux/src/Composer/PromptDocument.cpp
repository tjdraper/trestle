#include "Composer/PromptDocument.h"

#include "Composer/SmartPunctuation.h"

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
        const bool hadQuotes = !m_quotes.isEmpty();
        m_quotes = MarkdownQuote::all(m_document, m_highlighter->fences());
        // Their lines can be the same while the text above them grows.
        if (hadQuotes || !m_quotes.isEmpty()) {
            emit quotesChanged();
        }
    });
}

void PromptDocument::attach(QQuickTextDocument* editor, const QFont& font) {
    m_document.setDefaultFont(font);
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
            blocks.append(range(fence.opener, fence.closer));
        }
    }
    return blocks;
}

QVariantList PromptDocument::quotes() const {
    QVariantList blocks;
    for (const MarkdownQuote& quote : m_quotes) {
        blocks.append(range(quote.first, quote.last));
    }
    return blocks;
}

QVariantMap PromptDocument::range(int firstLine, int lastLine) const {
    const QTextBlock last = m_document.findBlockByNumber(lastLine);
    return {{QStringLiteral("start"), m_document.findBlockByNumber(firstLine).position()},
            {QStringLiteral("end"), last.position() + last.length() - 1}};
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

bool PromptDocument::typeSmartly(int selectionStart, int selectionEnd, const QString& typed) {
    const QTextBlock line = m_document.findBlock(selectionStart);
    const QString before = line.text().left(selectionStart - line.position());
    const qsizetype hyphens = typed == u"-" ? 0 : SmartPunctuation::hyphensToDash(before);
    const bool isQuote = typed == u"\"" || typed == u"'";
    if (hyphens == 0 && !isQuote) {
        return false;
    }
    insert(selectionStart, selectionEnd, typed);
    const int start = selectionStart - static_cast<int>(hyphens);
    if (MarkdownFence::isInCode(m_document, start, m_highlighter->fences())) {
        return true;
    }
    const QString dashes = SmartPunctuation::dashes(hyphens);
    const QString last = isQuote ? QString(SmartPunctuation::quote(typed.front(), before.chopped(hyphens) + dashes)) : typed;
    replace(start, static_cast<int>(hyphens + typed.size()), dashes + last);
    return true;
}

void PromptDocument::format(MarkdownFormatting::Style style, int selectionStart, int selectionEnd) {
    const MarkdownFormatting::Edit change =
        MarkdownFormatting::edit(style, text(), {.start = selectionStart, .length = selectionEnd - selectionStart});
    edit(change.range.start, change.range.length, change.replacement);
    emit selectionRequested(static_cast<int>(change.selection.start), static_cast<int>(change.selection.end()));
}
