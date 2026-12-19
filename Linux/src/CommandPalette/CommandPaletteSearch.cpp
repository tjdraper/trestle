#include "CommandPalette/CommandPaletteSearch.h"

#include <algorithm>

CommandPaletteSearch::CommandPaletteSearch(QList<CommandPaletteItem> items) : m_items(std::move(items)) {
    m_matchers.reserve(m_items.size());
    for (const CommandPaletteItem& item : m_items) {
        m_matchers.append(FuzzyMatcher(item.title));
    }
}

QList<qsizetype> CommandPaletteSearch::rank(const QString& query, const SearchPickHistory& history, const QDateTime& date) const {
    const QList<char32_t> term = FuzzyMatcher::fold(query);
    QList<qsizetype> ranked;
    if (term.isEmpty()) {
        const QHash<QString, double> weights = history.weights(date);
        for (qsizetype position = 0; position < m_items.size(); ++position) {
            if (m_items.at(position).isListedBeforeTyping) {
                ranked.append(position);
            }
        }
        std::ranges::stable_sort(ranked, [&](qsizetype lhs, qsizetype rhs) {
            return weights.value(m_items.at(lhs).id, 0) > weights.value(m_items.at(rhs).id, 0);
        });
        return ranked;
    }

    struct Match {
        qsizetype position = 0;
        double boost = 0;
        int score = 0;
    };
    const QHash<QString, double> boosts = history.boosts(FuzzyMatcher::foldedText(query), date);
    QList<Match> matches;
    for (qsizetype position = 0; position < m_items.size(); ++position) {
        if (const std::optional<int> score = m_matchers.at(position).score(term)) {
            matches.append({position, boosts.value(m_items.at(position).id, 0), *score});
        }
    }
    std::ranges::stable_sort(
        matches, [](const Match& lhs, const Match& rhs) { return lhs.boost != rhs.boost ? lhs.boost > rhs.boost : lhs.score > rhs.score; });
    ranked.reserve(matches.size());
    for (const Match& match : matches) {
        ranked.append(match.position);
    }
    return ranked;
}
