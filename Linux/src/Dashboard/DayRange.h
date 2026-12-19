#pragma once

#include <QDate>
#include <QDateTime>
#include <QString>

#include <optional>

// The days the dashboard narrows to, in this computer's time zone.
struct DayRange {
    enum class Kind : quint8 { Any, Today, Yesterday, LastWeek, LastMonth, Days };

    struct Interval {
        // At or after the first, and before the second.
        QDateTime since;
        QDateTime until;

        [[nodiscard]] bool contains(const QDateTime& time) const { return time.isValid() && time >= since && time < until; }
    };

    Kind kind = Kind::Any;
    // Only for Days.
    QDate from = {};
    QDate through = {};

    [[nodiscard]] QString title() const;
    // The times a session's `updatedAt` falls in, or none for any day.
    [[nodiscard]] std::optional<Interval> interval(QDate today) const;

    // The heading a session is listed under: Today, Yesterday, a weekday within the last week, then
    // the date.
    [[nodiscard]] static QString heading(const QDateTime& updatedAt, QDate today);

    bool operator==(const DayRange&) const = default;
};
