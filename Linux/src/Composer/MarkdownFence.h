#pragma once

#include <QList>
#include <QTextDocument>

// A fenced code block in a prompt, by the numbers of its opening line and its closing one, which is
// below 0 until it's typed.
struct MarkdownFence {
    int opener = 0;
    int closer = -1;

    [[nodiscard]] bool isComplete() const { return closer >= 0; }
    [[nodiscard]] bool contains(int line) const { return line >= opener && (closer < 0 || line <= closer); }

    // Every fence in the text, in order, found by looking closely only at lines that start with a
    // backtick or a tilde, so a long text is quick to scan.
    [[nodiscard]] static QList<MarkdownFence> all(const QTextDocument& document);
    // Whether Return on a line adds one rather than sends. The line that opens a fence counts as inside
    // it, and the line that closes one as outside.
    [[nodiscard]] static bool isInFence(int line, const QList<MarkdownFence>& fences);

    bool operator==(const MarkdownFence&) const = default;
};
