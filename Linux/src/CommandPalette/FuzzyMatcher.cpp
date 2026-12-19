#include "CommandPalette/FuzzyMatcher.h"

#include <QChar>

#include <algorithm>
#include <climits>

namespace {

constexpr int matchScore = 16;
constexpr int wordStartBonus = 24;
constexpr int consecutiveBonus = 24;
constexpr int gapPenalty = 1;
constexpr int invalid = INT_MIN / 4;

bool isMark(char32_t character) {
    const QChar::Category category = QChar::category(character);
    return category == QChar::Mark_NonSpacing || category == QChar::Mark_SpacingCombining || category == QChar::Mark_Enclosing;
}

// Width and compatibility forms as their plain letters, accents dropped, and case folded, as the
// Mac's `folding(options: [.caseInsensitive, .diacriticInsensitive, .widthInsensitive])` does.
QList<char32_t> foldCharacter(char32_t character) {
    const QString decomposed = QString::fromUcs4(&character, 1).normalized(QString::NormalizationForm_KD);
    QList<char32_t> folded;
    for (const char32_t part : decomposed.toCaseFolded().toUcs4()) {
        if (!isMark(part)) {
            folded.append(part);
        }
    }
    return folded;
}

bool startsWord(char32_t character, std::optional<char32_t> previous) {
    if (!QChar::isLetter(character) && !QChar::isNumber(character)) {
        return false;
    }
    if (!previous) {
        return true;
    }
    if (QChar::isLetter(character)) {
        return !QChar::isLetter(*previous) || (QChar::isUpper(character) && QChar::isLower(*previous));
    }
    return !QChar::isNumber(*previous);
}

} // namespace

FuzzyMatcher::FuzzyMatcher(const QString& name) {
    std::optional<char32_t> previous;
    for (const char32_t character : name.toUcs4()) {
        const QList<char32_t> folded = foldCharacter(character);
        for (qsizetype index = 0; index < folded.size(); ++index) {
            m_characters.append(folded.at(index));
            m_wordStarts.append(index == 0 && startsWord(character, previous));
        }
        // An accent written as a letter of its own belongs to the letter before it, as one Swift
        // Character holds both.
        if (!isMark(character)) {
            previous = character;
        }
    }
}

QList<char32_t> FuzzyMatcher::fold(const QString& query) {
    QList<char32_t> folded;
    for (const char32_t character : query.toUcs4()) {
        if (!QChar::isSpace(character)) {
            folded.append(foldCharacter(character));
        }
    }
    return folded;
}

QString FuzzyMatcher::foldedText(const QString& query) {
    const QList<char32_t> folded = fold(query);
    return QString::fromUcs4(folded.constData(), folded.size());
}

std::optional<int> FuzzyMatcher::score(const QList<char32_t>& query) const {
    if (query.isEmpty() || !containsInOrder(query)) {
        return std::nullopt;
    }

    // Finds the best-scoring placement of the query's letters. For each query letter, `match` holds
    // the best score with that letter at each name position, and `best` the best score with it at
    // or before each position, less the gap since.
    const qsizetype count = m_characters.size();
    QList<int> previousMatch(count, invalid);
    QList<int> previousBest(count, invalid);
    QList<int> match(count, invalid);
    QList<int> best(count, invalid);
    for (qsizetype queryPosition = 0; queryPosition < query.size(); ++queryPosition) {
        for (qsizetype position = 0; position < count; ++position) {
            match[position] = invalid;
            if (m_characters.at(position) == query.at(queryPosition)) {
                const int bonus = matchScore + (m_wordStarts.at(position) ? wordStartBonus : 0);
                if (queryPosition == 0) {
                    match[position] = bonus - (static_cast<int>(position) * gapPenalty);
                } else if (position > 0) {
                    int previous = previousMatch.at(position - 1) + consecutiveBonus;
                    if (position > 1) {
                        previous = std::max(previous, previousBest.at(position - 2) - gapPenalty);
                    }
                    if (previous > invalid / 2) {
                        match[position] = bonus + previous;
                    }
                }
            }
            best[position] = position > 0 ? std::max(match.at(position), best.at(position - 1) - gapPenalty) : match.at(position);
        }
        std::swap(previousMatch, match);
        std::swap(previousBest, best);
    }
    const int score = previousMatch.isEmpty() ? invalid : *std::ranges::max_element(previousMatch);
    if (score <= invalid / 2) {
        return std::nullopt;
    }
    return score;
}

bool FuzzyMatcher::containsInOrder(const QList<char32_t>& query) const {
    qsizetype remaining = 0;
    for (const char32_t character : m_characters) {
        if (character == query.at(remaining)) {
            ++remaining;
            if (remaining == query.size()) {
                return true;
            }
        }
    }
    return false;
}
