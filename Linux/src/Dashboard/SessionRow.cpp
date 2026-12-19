#include "Dashboard/SessionRow.h"

#include <QLocale>

namespace {

QString timeOf(const QDateTime& updatedAt, QDate today) {
    if (!updatedAt.isValid()) {
        return {};
    }
    const QDateTime here = updatedAt.toLocalTime();
    return here.date() == today ? QLocale().toString(here.time(), QLocale::ShortFormat)
                                : QLocale().toString(here.date(), QStringLiteral("MMM d"));
}

} // namespace

SessionRow::SessionRow(const SessionItem& item, QDate today, const QList<SearchHit::Part>& parts)
    : title(item.title()), location(item.location()), time(timeOf(item.summary.updatedAt, today)), snippet(highlighted(parts)),
      isPinned(item.summary.pinned), status(item.status()) {}

QString SessionRow::highlighted(const QList<SearchHit::Part>& parts) {
    QString text;
    for (const SearchHit::Part& part : parts) {
        const QString escaped = part.text.toHtmlEscaped().replace(u'\n', u' ');
        text += part.match ? QStringLiteral("<b>") + escaped + QStringLiteral("</b>") : escaped;
    }
    return text;
}
