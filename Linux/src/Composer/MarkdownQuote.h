#pragma once

#include "Composer/MarkdownFence.h"

#include <QList>
#include <QTextDocument>

// Quoted lines one after another in a prompt, by the numbers of the first and last.
struct MarkdownQuote {
    int first = 0;
    int last = 0;

    // Every quote in the text, in order, outside its complete code blocks.
    [[nodiscard]] static QList<MarkdownQuote> all(const QTextDocument& document, const QList<MarkdownFence>& fences);

    bool operator==(const MarkdownQuote&) const = default;
};
