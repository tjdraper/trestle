import Foundation
import TrestleKit

/// Groups sessions, newest first, by the day each was last updated: Today, Yesterday, a weekday
/// within the last week, then the date.
enum DaySections {
    struct Day {
        let title: String
        var items: [SessionItem]
    }

    static func group(_ items: [SessionItem], now: Date = .now, calendar: Calendar = .current) -> [Day] {
        var days: [Day] = []
        for item in items {
            let title = title(for: item.summary.updatedAt, now: now, calendar: calendar)
            if days.last?.title == title {
                days[days.count - 1].items.append(item)
            } else {
                days.append(Day(title: title, items: [item]))
            }
        }
        return days
    }

    private static func title(for date: Date?, now: Date, calendar: Calendar) -> String {
        guard let date else { return "Earlier" }
        if calendar.isDate(date, inSameDayAs: now) { return "Today" }
        if let yesterday = calendar.date(byAdding: .day, value: -1, to: now), calendar.isDate(date, inSameDayAs: yesterday) {
            return "Yesterday"
        }
        let start = calendar.startOfDay(for: now)
        if let weekAgo = calendar.date(byAdding: .day, value: -6, to: start), date >= weekAgo {
            return date.formatted(.dateTime.weekday(.wide))
        }
        let sameYear = calendar.isDate(date, equalTo: now, toGranularity: .year)
        return date.formatted(sameYear ? .dateTime.month(.wide).day() : .dateTime.month(.wide).day().year())
    }
}
