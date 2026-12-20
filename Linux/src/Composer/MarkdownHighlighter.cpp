#include "Composer/MarkdownHighlighter.h"

#include "Composer/PromptCompletion.h"

#include <QFontDatabase>
#include <QRegularExpression>
#include <QTextBlock>
#include <QTextDocument>

#include <algorithm>

namespace {

QRegularExpression pattern(const char* source) {
    return QRegularExpression(QLatin1String(source), QRegularExpression::UseUnicodePropertiesOption);
}

} // namespace

MarkdownHighlighter::MarkdownHighlighter(QTextDocument* document) : QSyntaxHighlighter(static_cast<QObject*>(document)) {
    m_highlightAll.setSingleShot(true);
    m_highlightAll.setInterval(0);
    connect(&m_highlightAll, &QTimer::timeout, this, &QSyntaxHighlighter::rehighlight);
    // Before the highlighter hears of an edit itself, since it needs to know where the fences are.
    connect(document, &QTextDocument::contentsChange, this, &MarkdownHighlighter::findFences);
    setDocument(document);
}

void MarkdownHighlighter::setColors(const QVariantMap& colors) {
    const auto role = [&colors](const char* name) { return colors.value(QLatin1String(name)).value<QColor>(); };
    m_secondary = role("secondaryText");
    m_markup = role("tertiaryText");
    m_accent = role("accent");
    m_codeFill = role("fill");
    m_highlightAll.start();
}

void MarkdownHighlighter::setMentions(const QSet<QString>& mentions) {
    if (mentions != m_mentions) {
        m_mentions = mentions;
        m_highlightAll.start();
    }
}

void MarkdownHighlighter::findFences() {
    m_fences = MarkdownFence::all(*document());
    QStringList lines;
    for (const MarkdownFence& fence : std::as_const(m_fences)) {
        lines.append(document()->findBlockByNumber(fence.opener).text());
        lines.append(fence.isComplete() ? document()->findBlockByNumber(fence.closer).text() : QString());
    }
    if (lines != m_fenceLines) {
        m_fenceLines = lines;
        m_highlightAll.start();
    }
}

QTextCharFormat MarkdownHighlighter::codeFormat() const {
    QTextCharFormat format;
    format.setFontFamilies(QFontDatabase::systemFont(QFontDatabase::FixedFont).families());
    format.setFontFixedPitch(true);
    return format;
}

void MarkdownHighlighter::add(qsizetype start, qsizetype length, const QTextCharFormat& added) {
    for (qsizetype index = start; index < start + length;) {
        QTextCharFormat merged = format(static_cast<int>(index));
        qsizetype end = index + 1;
        while (end < start + length && format(static_cast<int>(end)) == merged) {
            ++end;
        }
        merged.merge(added);
        setFormat(static_cast<int>(index), static_cast<int>(end - index), merged);
        index = end;
    }
}

void MarkdownHighlighter::mark(qsizetype start, qsizetype length) {
    QTextCharFormat format;
    format.setForeground(m_markup);
    add(start, length, format);
}

void MarkdownHighlighter::highlightBlock(const QString& text) {
    static const QRegularExpression heading = pattern(R"(^ {0,3}(#{1,6})(?:[ \t]|$))");
    static const QRegularExpression quote = pattern("^ {0,3}(>(?: ?>)*)");
    static const QRegularExpression listItem = pattern(R"(^\s*([-*+]|\d{1,9}[.)])[ \t])");
    const int line = currentBlock().blockNumber();
    // A fence without its closing line yet stays plain text until it's complete.
    const auto fence =
        std::ranges::find_if(m_fences, [line](const MarkdownFence& each) { return each.isComplete() && each.contains(line); });
    if (fence != m_fences.end()) {
        add(0, text.size(), codeFormat());
        if (line == fence->opener || line == fence->closer) {
            mark(0, text.size());
        }
        return;
    }
    QTextCharFormat secondary;
    secondary.setForeground(m_secondary);
    int from = 0;
    if (const auto found = heading.match(text); found.hasMatch()) {
        QTextCharFormat bold;
        bold.setFontWeight(QFont::Bold);
        add(0, text.size(), bold);
        mark(found.capturedStart(1), found.capturedLength(1));
        from = static_cast<int>(found.capturedEnd());
    } else if (const auto quoted = quote.match(text); quoted.hasMatch()) {
        add(0, text.size(), secondary);
        mark(quoted.capturedStart(1), quoted.capturedLength(1));
    } else if (const auto item = listItem.match(text); item.hasMatch()) {
        add(item.capturedStart(1), item.capturedLength(1), secondary);
    }
    highlightInline(text, from);
    highlightTokens(text);
}

void MarkdownHighlighter::highlightInline(const QString& text, int from) {
    static const QRegularExpression codeSpan = pattern(R"((?<!`)(`+)(?!`)(.+?)(?<!`)(\1)(?!`))");
    static const QRegularExpression link = pattern(R"(\[([^\]\n]+)\]\(([^)\s]+)\))");
    static const QRegularExpression strong = pattern(R"((\*\*|__)(?=\S)(.+?)(?<=\S)(\1))");
    static const QRegularExpression emphasis = pattern(R"((?<![*\w])(\*)(?![*\s])(.+?)(?<![*\s])(\*)(?![*\w]))");
    static const QRegularExpression underscore = pattern(R"((?<![_\w])(_)(?![_\s])(.+?)(?<![_\s])(_)(?![_\w]))");
    static const QRegularExpression struck = pattern(R"((~~)(?=\S)(.+?)(?<=\S)(~~))");

    // Code spans first, since nothing inside one is Markdown.
    QList<std::pair<qsizetype, qsizetype>> code;
    for (const QRegularExpressionMatch& found : codeSpan.globalMatch(text, from)) {
        code.append({found.capturedStart(), found.capturedEnd()});
        QTextCharFormat span = codeFormat();
        span.setBackground(m_codeFill);
        add(found.capturedStart(2), found.capturedLength(2), span);
        mark(found.capturedStart(1), found.capturedLength(1));
        mark(found.capturedStart(3), found.capturedLength(3));
    }
    const auto isInCode = [&code](const QRegularExpressionMatch& found) {
        return std::ranges::any_of(
            code, [&found](const auto& span) { return found.capturedStart() < span.second && span.first < found.capturedEnd(); });
    };
    for (const QRegularExpressionMatch& found : link.globalMatch(text, from)) {
        if (!isInCode(found)) {
            QTextCharFormat format;
            format.setForeground(m_accent);
            add(found.capturedStart(1), found.capturedLength(1), format);
            mark(found.capturedStart(), 1);
            mark(found.capturedEnd(1), found.capturedEnd() - found.capturedEnd(1));
        }
    }
    QTextCharFormat bold;
    bold.setFontWeight(QFont::Bold);
    QTextCharFormat italic;
    italic.setFontItalic(true);
    QTextCharFormat strikethrough;
    strikethrough.setFontStrikeOut(true);
    const QList<std::pair<const QRegularExpression*, const QTextCharFormat*>> wrapped{
        {&strong, &bold}, {&emphasis, &italic}, {&underscore, &italic}, {&struck, &strikethrough}};
    for (const auto& [expression, format] : wrapped) {
        for (const QRegularExpressionMatch& found : expression->globalMatch(text, from)) {
            if (!isInCode(found)) {
                add(found.capturedStart(2), found.capturedLength(2), *format);
                mark(found.capturedStart(1), found.capturedLength(1));
                mark(found.capturedStart(3), found.capturedLength(3));
            }
        }
    }
}

// A slash command at the start of the prompt and chosen @-mentions, outside code, in the accent color.
void MarkdownHighlighter::highlightTokens(const QString& text) {
    static const QRegularExpression command = pattern(R"(^/[^\s]+)");
    static const QRegularExpression mention = pattern(R"((?<!\S)@[^\s]+)");
    QTextCharFormat token;
    token.setForeground(m_accent);
    if (currentBlock().blockNumber() == 0) {
        if (const auto found = command.match(text); found.hasMatch()) {
            add(0, found.capturedLength(), token);
        }
    }
    if (m_mentions.isEmpty()) {
        return;
    }
    for (const QRegularExpressionMatch& found : mention.globalMatch(text)) {
        const bool isCode = format(static_cast<int>(found.capturedStart())).fontFixedPitch();
        if (!isCode && !MentionedPrompt::chosenPath(found.captured().sliced(1), m_mentions).isEmpty()) {
            add(found.capturedStart(), found.capturedLength(), token);
        }
    }
}
