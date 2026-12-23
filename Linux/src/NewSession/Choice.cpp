#include "NewSession/Choice.h"

#include <algorithm>

namespace {

// Without case or accents, so "cafe" finds "Café".
QString folded(const QString& text) {
    QString plain = text.normalized(QString::NormalizationForm_KD);
    plain.removeIf([](QChar each) { return each.category() == QChar::Mark_NonSpacing; });
    return plain.toCaseFolded();
}

} // namespace

QList<Choice> Choice::matching(const QString& query, const QList<Choice>& choices) {
    const QStringList words = folded(query).simplified().split(u' ', Qt::SkipEmptyParts);
    if (words.isEmpty()) {
        return choices;
    }
    QList<Choice> found;
    for (const Choice& choice : choices) {
        const QString title = folded(choice.title);
        const QString detail = folded(choice.detail);
        if (std::ranges::all_of(words, [&](const QString& word) { return title.contains(word) || detail.contains(word); })) {
            found.append(choice);
        }
    }
    return found;
}
