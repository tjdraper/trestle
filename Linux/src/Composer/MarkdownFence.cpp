#include "Composer/MarkdownFence.h"

#include <QRegularExpression>
#include <QTextBlock>

#include <algorithm>

namespace {

// CommonMark closes a fence with at least as many of the same character and nothing after.
bool closesFence(const QString& line, const QString& marker) {
    const QString trimmed = line.trimmed();
    return trimmed.size() >= marker.size() && std::ranges::all_of(trimmed, [&marker](QChar each) { return each == marker.front(); });
}

bool startsLikeFence(const QString& line) {
    const auto* first = std::ranges::find_if(line, [](QChar each) { return each != u' ' && each != u'\t'; });
    return first != line.end() && (*first == u'`' || *first == u'~');
}

} // namespace

QList<MarkdownFence> MarkdownFence::all(const QTextDocument& document) {
    static const QRegularExpression opening(QStringLiteral("^ {0,3}(`{3,}|~{3,})"));
    QList<MarkdownFence> fences;
    QString marker;
    for (QTextBlock block = document.begin(); block.isValid(); block = block.next()) {
        const QString line = block.text();
        if (!startsLikeFence(line)) {
            continue;
        }
        if (!marker.isEmpty()) {
            if (closesFence(line, marker)) {
                fences.last().closer = block.blockNumber();
                marker.clear();
            }
        } else if (const auto match = opening.match(line); match.hasMatch()) {
            marker = match.captured(1);
            fences.append(MarkdownFence{.opener = block.blockNumber()});
        }
    }
    return fences;
}

bool MarkdownFence::isInFence(int line, const QList<MarkdownFence>& fences) {
    return std::ranges::any_of(fences, [line](const MarkdownFence& fence) { return fence.contains(line) && line != fence.closer; });
}

bool MarkdownFence::isInCode(const QTextDocument& document, int position, const QList<MarkdownFence>& fences) {
    const QTextBlock line = document.findBlock(position);
    return isInFence(line.blockNumber(), fences) || line.text().left(position - line.position()).count(u'`') % 2 == 1;
}
