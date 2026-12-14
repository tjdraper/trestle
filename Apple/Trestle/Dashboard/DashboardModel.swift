import Foundation
import Observation
import TrestleKit

/// One session on one runner, as the dashboard lists it.
struct SessionItem: Identifiable {
    let link: RunnerLink
    let summary: SessionSummary

    var id: String { Self.id(runnerID: link.id, sessionId: summary.sessionId) }
    var reference: SessionReference { SessionReference(runnerID: link.id, sessionId: summary.sessionId) }
    var project: Project? { link.sessions.project(summary.projectId) }
    var folder: SessionFolder? { link.sessions.folder(summary.folderId) }

    /// A harness titles a session from its first prompt, which can run to a paragraph.
    var title: String {
        let title = summary.title?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        return title.isEmpty ? "Untitled Session" : title
    }

    static func id(runnerID: String, sessionId: String) -> String { "\(runnerID)|\(sessionId)" }
}

/// Where the sidebar points the list.
enum SidebarPlace: Hashable {
    case all
    case needsYou
    case pinned
    /// Folders are matched by name across runners, so a folder reads as one place wherever its
    /// sessions run.
    case folder(String)
    case runner(String)
    case project(runnerID: String, projectId: String)
}

enum StatusFilter: String, CaseIterable, Identifiable {
    case any, waiting, working, finished, inTerminal, open, closed

    var id: Self { self }

    var title: String {
        switch self {
        case .any: "Any Status"
        case .waiting: "Waiting on You"
        case .working: "Working"
        case .finished: "Finished"
        case .inTerminal: "In a Terminal"
        case .open: "Open"
        case .closed: "Closed"
        }
    }
}

enum DayRange: Hashable {
    case any, today, yesterday, lastWeek, lastMonth
    /// From the start of the first day to the end of the last, in this device's time zone.
    case days(from: Date, through: Date)

    var title: String {
        switch self {
        case .any: "Any Day"
        case .today: "Today"
        case .yesterday: "Yesterday"
        case .lastWeek: "Last 7 Days"
        case .lastMonth: "Last 30 Days"
        case let .days(from, through):
            Calendar.current.isDate(from, inSameDayAs: through)
                ? from.formatted(date: .abbreviated, time: .omitted)
                : "\(from.formatted(date: .abbreviated, time: .omitted)) – \(through.formatted(date: .abbreviated, time: .omitted))"
        }
    }

    /// The times a session's `updatedAt` falls in: at or after the first, and before the second.
    func interval(now: Date = .now, calendar: Calendar = .current) -> (since: Date, until: Date)? {
        let today = calendar.startOfDay(for: now)
        func day(_ offset: Int, from date: Date = today) -> Date {
            calendar.date(byAdding: .day, value: offset, to: calendar.startOfDay(for: date)) ?? date
        }
        return switch self {
        case .any: nil
        case .today: (today, day(1))
        case .yesterday: (day(-1), today)
        case .lastWeek: (day(-6), day(1))
        case .lastMonth: (day(-29), day(1))
        case let .days(from, through): (calendar.startOfDay(for: from), day(1, from: max(from, through)))
        }
    }
}

/// What the dashboard shows: where the sidebar points, the filters, and the search.
@MainActor
@Observable
final class DashboardModel {
    var place = SidebarPlace.all
    var lineId: String?
    var status = StatusFilter.any
    var days = DayRange.any
    var query = ""
    let seen: SeenSessions
    let search = DashboardSearch()
    /// The last thing that failed, for an alert.
    var failure: String?

    init(seen: SeenSessions) {
        self.seen = seen
    }

    /// Runs a change on a runner, showing why if it fails.
    func perform(_ work: @escaping () async throws -> Void) {
        Task {
            do {
                try await work()
            } catch {
                failure = FailureText.describe(error)
            }
        }
    }

    var isFiltered: Bool { lineId != nil || status != .any || days != .any }

    func clearFilters() {
        lineId = nil
        status = .any
        days = .any
    }

    /// Every session the sidebar and filters let through, newest first.
    func items(in links: [RunnerLink]) -> [SessionItem] {
        let interval = days.interval()
        return links
            .flatMap { link in link.sessions.byID.values.map { SessionItem(link: link, summary: $0) } }
            .filter { isInPlace($0) && passesFilters($0, interval: interval) }
            .sorted { ($0.summary.updatedAt ?? .distantPast) > ($1.summary.updatedAt ?? .distantPast) }
    }

    func isInPlace(_ item: SessionItem) -> Bool {
        switch place {
        case .all: true
        case .needsYou: needsYou(item)
        case .pinned: item.summary.pinned
        case .folder(let name): item.folder.map { $0.name.localizedCaseInsensitiveCompare(name) == .orderedSame } ?? false
        case .runner(let runnerID): item.link.id == runnerID
        case let .project(runnerID, projectId): item.link.id == runnerID && item.summary.projectId == projectId
        }
    }

    func passesFilters(_ item: SessionItem, interval: (since: Date, until: Date)?) -> Bool {
        if let lineId, item.summary.lineId != lineId { return false }
        if let interval {
            guard let updatedAt = item.summary.updatedAt, updatedAt >= interval.since, updatedAt < interval.until else { return false }
        }
        return switch status {
        case .any: true
        case .waiting: item.summary.status == .waitingOnPerson
        case .working: item.summary.status == .running
        case .finished: isUnseenFinish(item)
        case .inTerminal: item.summary.status == .heldByTerminal
        case .open: item.summary.status == .idle
        case .closed: item.summary.status == .closed
        }
    }

    /// Waiting on a permission request or a form, or finished since this device last looked.
    func needsYou(_ item: SessionItem) -> Bool {
        item.summary.status == .waitingOnPerson || isUnseenFinish(item)
    }

    func isUnseenFinish(_ item: SessionItem) -> Bool {
        seen.isUnseenFinish(
            item.summary, on: item.link.id, stopped: item.link.sessions.stoppedWhileWatched.contains(item.summary.sessionId)
        )
    }

    /// The runner a new session starts on, and its project, from where the sidebar points.
    var placeRunnerID: String? {
        switch place {
        case .runner(let runnerID), .project(let runnerID, _): runnerID
        default: nil
        }
    }

    /// The filters search sends to one runner, or nil when nothing on it can match.
    func searchFilter(for link: RunnerLink) -> SessionFilter? {
        var filter = SessionFilter(lineId: lineId)
        if let interval = days.interval() {
            filter.since = interval.since
            filter.until = interval.until
        }
        switch place {
        case .runner(let runnerID):
            guard link.id == runnerID else { return nil }
        case let .project(runnerID, projectId):
            guard link.id == runnerID else { return nil }
            filter.projectId = projectId
        case .folder(let name):
            guard let folder = link.sessions.folder(named: name) else { return nil }
            filter.folderId = folder.folderId
        case .all, .needsYou, .pinned:
            break
        }
        return filter
    }
}

/// A session a window shows, by its runner and ID, and the message to open it at.
struct SessionReference: Codable, Hashable {
    let runnerID: String
    let sessionId: String
    var messageId: String?
}
