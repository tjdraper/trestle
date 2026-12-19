#pragma once

#include <QList>
#include <QString>

#include <optional>

// Scores how well a typed query matches one name. The query's letters must appear in the name in
// order. Letters at the start of words and runs of consecutive letters score higher, so "tws" finds
// the-web-site and "web" ranks website above names that merely contain those letters.
class FuzzyMatcher {
public:
    explicit FuzzyMatcher(const QString& name);

    // The query as it's matched: case, accents and spaces ignored.
    [[nodiscard]] static QList<char32_t> fold(const QString& query);
    // The folded query as text, for keying what was picked for it.
    [[nodiscard]] static QString foldedText(const QString& query);

    // None when the name doesn't contain the query's letters in order. Takes a query already passed
    // through `fold`.
    [[nodiscard]] std::optional<int> score(const QList<char32_t>& query) const;

private:
    [[nodiscard]] bool containsInOrder(const QList<char32_t>& query) const;

    // Folded once up front, because folding every name again on each keystroke is too slow.
    QList<char32_t> m_characters;
    QList<bool> m_wordStarts;
};
