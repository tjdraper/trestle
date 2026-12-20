#include "Composer/MarkdownFormatting.h"

#include <QRegularExpression>
#include <QStringList>

#include <algorithm>
#include <functional>

namespace {

using MarkdownFormatting::Edit;
using MarkdownFormatting::Range;

// The whole lines a selection touches, with the last one's line break.
Range linesOf(const QString& text, Range selection) {
    const qsizetype start = selection.start == 0 ? 0 : text.lastIndexOf(u'\n', selection.start - 1) + 1;
    const qsizetype last = selection.length == 0 ? selection.start : selection.end() - 1;
    const qsizetype breakAt = text.indexOf(u'\n', last);
    return {.start = start, .length = (breakAt < 0 ? text.size() : breakAt + 1) - start};
}

// Takes the markers off when the selection has them, inside or just outside it, and puts them on
// otherwise, with nothing selected leaving the cursor between them.
Edit wrap(const QString& marker, const QString& text, Range selection) {
    const qsizetype length = marker.size();
    const QString selected = text.sliced(selection.start, selection.length);
    // `_text_` inside `__text__` is bold, not italic, so italic leaves it alone.
    const bool isBolds = marker == u"_" && selected.startsWith(u"__") && selected.endsWith(u"__");
    if (selected.size() >= 2 * length && selected.startsWith(marker) && selected.endsWith(marker) && !isBolds) {
        const QString unwrapped = selected.sliced(length, selected.size() - (2 * length));
        return {.range = selection, .replacement = unwrapped, .selection = {.start = selection.start, .length = unwrapped.size()}};
    }
    const Range outside{.start = selection.start - length, .length = selection.length + (2 * length)};
    if (outside.start >= 0 && outside.end() <= text.size() && QStringView(text).sliced(outside.start, length) == marker &&
        QStringView(text).sliced(selection.end(), length) == marker) {
        const bool isInsideBold = marker == u"_" && outside.start > 0 && outside.end() < text.size() &&
                                  text.at(outside.start - 1) == u'_' && text.at(outside.end()) == u'_';
        if (!isInsideBold) {
            return {.range = outside, .replacement = selected, .selection = {.start = outside.start, .length = selection.length}};
        }
    }
    return {.range = selection,
            .replacement = marker + selected + marker,
            .selection = {.start = selection.start + length, .length = selection.length}};
}

// The selection as a link's text, with the cursor where the address goes.
Edit link(const QString& text, Range selection) {
    const QString selected = text.sliced(selection.start, selection.length);
    const QString replacement = u'[' + selected + QStringLiteral("]()");
    const qsizetype cursor = selected.isEmpty() ? selection.start + 1 : selection.start + replacement.size() - 1;
    return {.range = selection, .replacement = replacement, .selection = {.start = cursor, .length = 0}};
}

struct Lines {
    Range range;
    QStringList rows;
    // The last one's line break, when it has one.
    QString ending;
};

Lines selectedLines(const QString& text, Range selection) {
    const Range range = linesOf(text, selection);
    QString block = text.sliced(range.start, range.length);
    const QString ending = block.endsWith(u'\n') ? QStringLiteral("\n") : QString();
    block.chop(ending.size());
    return {.range = range, .rows = block.split(u'\n'), .ending = ending};
}

// Fences on lines of their own around the selected lines, or taken off when they're fenced.
Edit codeBlock(const QString& text, Range selection) {
    const Lines lines = selectedLines(text, selection);
    const QString fence = QStringLiteral("```");
    if (lines.rows.size() >= 2 && lines.rows.constFirst().startsWith(fence) && lines.rows.constLast() == fence) {
        const QString body = lines.rows.sliced(1, lines.rows.size() - 2).join(u'\n');
        return {.range = lines.range, .replacement = body + lines.ending, .selection = {.start = lines.range.start, .length = body.size()}};
    }
    const QString body = lines.rows.join(u'\n');
    return {.range = lines.range,
            .replacement = fence + u'\n' + body + u'\n' + fence + lines.ending,
            .selection = {.start = lines.range.start + fence.size() + 1, .length = body.size()}};
}

// A prefix on each selected line, or taken off when every line with text has one already.
Edit prefixLines(const QString& text, Range selection, const QRegularExpression& pattern, const std::function<QString(int)>& prefix) {
    const Lines lines = selectedLines(text, selection);
    const bool hasText = std::ranges::any_of(lines.rows, [](const QString& row) { return !row.isEmpty(); });
    const bool removes = hasText && std::ranges::all_of(lines.rows, [&pattern](const QString& row) {
                             return row.isEmpty() || pattern.match(row).hasMatch();
                         });
    QStringList changed;
    int number = 0;
    for (const QString& row : lines.rows) {
        if (removes) {
            changed.append(row.sliced(std::max<qsizetype>(0, pattern.match(row).capturedEnd())));
        } else if (row.isEmpty() && lines.rows.size() > 1) {
            changed.append(row);
        } else {
            changed.append(prefix(number++) + row);
        }
    }
    const QString body = changed.join(u'\n');
    // A single empty line gets the prefix with the cursor after it, to type the first item.
    const bool isNew = lines.rows.size() == 1 && lines.rows.constFirst().isEmpty();
    return {.range = lines.range,
            .replacement = body + lines.ending,
            .selection = isNew ? Range{.start = lines.range.start + body.size(), .length = 0}
                               : Range{.start = lines.range.start, .length = body.size()}};
}

} // namespace

namespace MarkdownFormatting {

Edit edit(Style style, const QString& text, Range selection) {
    static const QRegularExpression bullet(QStringLiteral("^- "));
    static const QRegularExpression number(QStringLiteral("^\\d+\\. "));
    static const QRegularExpression quote(QStringLiteral("^> "));
    switch (style) {
    case Style::Bold:
        return wrap(QStringLiteral("**"), text, selection);
    case Style::Italic:
        return wrap(QStringLiteral("_"), text, selection);
    case Style::Code:
        return wrap(QStringLiteral("`"), text, selection);
    case Style::CodeBlock:
        return codeBlock(text, selection);
    case Style::BulletList:
        return prefixLines(text, selection, bullet, [](int) { return QStringLiteral("- "); });
    case Style::NumberedList:
        return prefixLines(text, selection, number, [](int index) { return QStringLiteral("%1. ").arg(index + 1); });
    case Style::Quote:
        return prefixLines(text, selection, quote, [](int) { return QStringLiteral("> "); });
    case Style::Link:
        break;
    }
    return link(text, selection);
}

} // namespace MarkdownFormatting
