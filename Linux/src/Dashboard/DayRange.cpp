#include "Dashboard/DayRange.h"

#include <QCoreApplication>
#include <QLocale>

#include <algorithm>

namespace {

QString text(const char* source) {
    return QCoreApplication::translate("DayRange", source);
}

} // namespace

QString DayRange::title() const {
    switch (kind) {
    case Kind::Any:
        return text("Any Day");
    case Kind::Today:
        return text("Today");
    case Kind::Yesterday:
        return text("Yesterday");
    case Kind::LastWeek:
        return text("Last 7 Days");
    case Kind::LastMonth:
        return text("Last 30 Days");
    case Kind::Days:
        break;
    }
    const QString first = QLocale().toString(from, QLocale::ShortFormat);
    return from == through ? first : first + QStringLiteral(" – ") + QLocale().toString(through, QLocale::ShortFormat);
}

std::optional<DayRange::Interval> DayRange::interval(QDate today) const {
    // `last` is the last day in it.
    const auto days = [](QDate first, QDate last) { return Interval{.since = first.startOfDay(), .until = last.addDays(1).startOfDay()}; };
    switch (kind) {
    case Kind::Any:
        return std::nullopt;
    case Kind::Today:
        return days(today, today);
    case Kind::Yesterday:
        return days(today.addDays(-1), today.addDays(-1));
    case Kind::LastWeek:
        return days(today.addDays(-6), today);
    case Kind::LastMonth:
        return days(today.addDays(-29), today);
    case Kind::Days:
        break;
    }
    return days(from, std::max(from, through));
}

QString DayRange::heading(const QDateTime& updatedAt, QDate today) {
    if (!updatedAt.isValid()) {
        return text("Earlier");
    }
    const QDate day = updatedAt.toLocalTime().date();
    if (day == today) {
        return text("Today");
    }
    if (day == today.addDays(-1)) {
        return text("Yesterday");
    }
    if (day > today.addDays(-7) && day < today) {
        return QLocale().dayName(day.dayOfWeek());
    }
    return QLocale().toString(day, day.year() == today.year() ? QStringLiteral("MMMM d") : QStringLiteral("MMMM d, yyyy"));
}
