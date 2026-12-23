#pragma once

#include <QString>

// What typed punctuation turns into, as macOS has it built in and Qt doesn't. The rules follow what
// macOS's own text checker does, apart from Markdown's emphasis marks, which it doesn't know.
namespace SmartPunctuation {

// The curly quote or apostrophe a straight one becomes, which opens or closes by the text before it on
// its line.
[[nodiscard]] QChar quote(QChar straight, QStringView before);
// How many hyphens in a row end the text, or 0 when they're too few to become a dash.
[[nodiscard]] qsizetype hyphensToDash(QStringView before);
[[nodiscard]] QString dashes(qsizetype hyphens);

} // namespace SmartPunctuation
