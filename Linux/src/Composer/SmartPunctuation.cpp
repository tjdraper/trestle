#include "Composer/SmartPunctuation.h"

namespace {

constexpr QChar openingDouble = u'\u201C';
constexpr QChar closingDouble = u'\u201D';
constexpr QChar openingSingle = u'\u2018';
constexpr QChar closingSingle = u'\u2019';
constexpr QChar emDash = u'\u2014';

bool opensAfter(QStringView before, QChar opening) {
    // Emphasis goes inside or outside its quotes, so what counts is the character before its marks.
    while (!before.isEmpty() && QStringView(u"*_~").contains(before.back())) {
        before.chop(1);
    }
    if (before.isEmpty()) {
        return true;
    }
    const QChar last = before.back();
    // One quote opens straight after another only when it's of the other kind, so "" makes an empty pair.
    if (last == openingDouble || last == openingSingle) {
        return last != opening;
    }
    return last.isSpace() || last.category() == QChar::Punctuation_Open || last.category() == QChar::Punctuation_Dash ||
           QStringView(u"<>=/").contains(last);
}

} // namespace

QChar SmartPunctuation::quote(QChar straight, QStringView before) {
    if (straight == u'"') {
        return opensAfter(before, openingDouble) ? openingDouble : closingDouble;
    }
    return opensAfter(before, openingSingle) ? openingSingle : closingSingle;
}

qsizetype SmartPunctuation::hyphensToDash(QStringView before) {
    qsizetype hyphens = 0;
    while (before.endsWith(u'-')) {
        before.chop(1);
        ++hyphens;
    }
    return hyphens >= 2 ? hyphens : 0;
}

QString SmartPunctuation::dashes(qsizetype hyphens) {
    return {hyphens / 2, emDash};
}
