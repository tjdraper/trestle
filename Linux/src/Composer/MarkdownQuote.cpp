#include "Composer/MarkdownQuote.h"

#include <QTextBlock>

#include <algorithm>

namespace {

// Markdown takes a line indented further as code.
constexpr qsizetype deepestIndent = 3;

bool isQuoted(const QString& line) {
    const auto* mark = std::ranges::find_if(line, [](QChar each) { return each != u' '; });
    return mark != line.end() && *mark == u'>' && mark - line.begin() <= deepestIndent;
}

} // namespace

QList<MarkdownQuote> MarkdownQuote::all(const QTextDocument& document, const QList<MarkdownFence>& fences) {
    QList<MarkdownQuote> quotes;
    for (QTextBlock block = document.begin(); block.isValid(); block = block.next()) {
        if (!isQuoted(block.text())) {
            continue;
        }
        const int line = block.blockNumber();
        if (std::ranges::any_of(fences, [line](const MarkdownFence& fence) { return fence.isComplete() && fence.contains(line); })) {
            continue;
        }
        if (!quotes.isEmpty() && quotes.last().last == line - 1) {
            quotes.last().last = line;
        } else {
            quotes.append(MarkdownQuote{.first = line, .last = line});
        }
    }
    return quotes;
}
