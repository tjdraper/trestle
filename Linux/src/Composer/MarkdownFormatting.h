#pragma once

#include <QString>

// The composer's formatting buttons as edits to the prompt's Markdown: markers wrapped around the
// selection, or taken off when they're there already, and prefixes on each selected line.
namespace MarkdownFormatting {

enum class Style : quint8 { Bold, Italic, Code, CodeBlock, BulletList, NumberedList, Quote, Link };

struct Range {
    qsizetype start = 0;
    qsizetype length = 0;

    [[nodiscard]] qsizetype end() const { return start + length; }
    bool operator==(const Range&) const = default;
};

// The text in `range` becomes `replacement`, and `selection` is selected after it.
struct Edit {
    Range range;
    QString replacement;
    Range selection;

    bool operator==(const Edit&) const = default;
};

[[nodiscard]] Edit edit(Style style, const QString& text, Range selection);

} // namespace MarkdownFormatting
