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
    var status: SessionStatus { SessionStatus(summary) }
    var isArchived: Bool { summary.archived == true }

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
    case archived
    /// A project in the Favorites section, which shows the same sessions as the project under its
    /// runner, without both rows showing as selected.
    case favorite(runnerID: String, projectId: String)
    case runner(String)
    case project(runnerID: String, projectId: String)

    /// The project it points at, from Favorites or a runner's list.
    var project: (runnerID: String, projectId: String)? {
        switch self {
        case let .favorite(runnerID, projectId), let .project(runnerID, projectId): (runnerID, projectId)
        default: nil
        }
    }
}

enum StatusFilter: String, CaseIterable, Identifiable {
    case any, needsYou, working, unread, inTerminal, problem

    var id: Self { self }

    var title: String {
        switch self {
        case .any: "Any Status"
        case .needsYou: "Needs You"
        case .working: "Working"
        case .unread: "Unread"
        case .inTerminal: "In Terminal"
        case .problem: "Problem"
        }
    }

    func matches(_ status: SessionStatus) -> Bool {
        switch (self, status) {
        case (.any, _), (.needsYou, .needsYou), (.working, .working), (.unread, .unread), (.inTerminal, .inTerminal), (.problem, .problem):
            true
        default:
            false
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
    let search = DashboardSearch()
    /// The selected sessions in the list, by `SessionItem.id`.
    var selection: Set<String> = []
    /// The last thing that failed, for an alert.
    var failure: String?
    /// The session whose title is being edited in the list.
    var renamingSessionID: String?
    /// The sessions waiting on a person to confirm deleting them.
    var deleting: [SessionItem] = []
    var isStartingSession = false
    /// Set to put the cursor in the search field.
    var isSearchFocused = false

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

    /// Every session the sidebar and filters let through, newest first. Archived sessions show only
    /// in Archived, and in search.
    func items(in links: [RunnerLink]) -> [SessionItem] {
        let interval = days.interval()
        return links
            .flatMap { link in link.sessions.byID.values.map { SessionItem(link: link, summary: $0) } }
            .filter { $0.isArchived == (place == .archived) && isInPlace($0) && passesFilters($0, interval: interval) }
            .sorted { ($0.summary.updatedAt ?? .distantPast) > ($1.summary.updatedAt ?? .distantPast) }
    }

    func isInPlace(_ item: SessionItem) -> Bool {
        if let (runnerID, projectId) = place.project {
            return item.link.id == runnerID && item.summary.projectId == projectId
        }
        return switch place {
        case .needsYou: needsYou(item)
        case .pinned: item.summary.pinned
        case .archived: item.isArchived
        case .runner(let runnerID): item.link.id == runnerID
        case .all, .favorite, .project: true
        }
    }

    func passesFilters(_ item: SessionItem, interval: (since: Date, until: Date)?) -> Bool {
        if let lineId, item.summary.lineId != lineId { return false }
        if let interval {
            guard let updatedAt = item.summary.updatedAt, updatedAt >= interval.since, updatedAt < interval.until else { return false }
        }
        return status.matches(item.status)
    }

    /// The sessions with these IDs, from the search's results while searching, since a result can
    /// be one the list doesn't show.
    func items(withIDs ids: Set<String>, in links: [RunnerLink]) -> [SessionItem] {
        let results = isSearching ? search.results.map(\.item) : []
        return ids.compactMap { id in
            results.first { $0.id == id } ?? links.lazy.compactMap { link in
                link.sessions.byID.values.first { SessionItem.id(runnerID: link.id, sessionId: $0.sessionId) == id }
                    .map { SessionItem(link: link, summary: $0) }
            }.first
        }
    }

    var isSearching: Bool {
        !query.trimmingCharacters(in: .whitespaces).isEmpty
    }

    /// The session's window, at the message a search matched in it.
    func reference(for item: SessionItem) -> SessionReference {
        var reference = item.reference
        if isSearching { reference.messageId = search.results.first { $0.id == item.id }?.hit.messageId }
        return reference
    }

    /// A request, a form, a problem, or unread messages, in a session that isn't archived.
    func needsYou(_ item: SessionItem) -> Bool {
        !item.isArchived && item.status.needsYou
    }

    /// The runner a new session starts on, and its project, from where the sidebar points.
    var placeRunnerID: String? {
        if case .runner(let runnerID) = place { return runnerID }
        return place.project?.runnerID
    }

    /// The filters search sends to one runner, or nil when nothing on it can match.
    func searchFilter(for link: RunnerLink) -> SessionFilter? {
        var filter = SessionFilter(lineId: lineId)
        if let interval = days.interval() {
            filter.since = interval.since
            filter.until = interval.until
        }
        if case .runner(let runnerID) = place, link.id != runnerID { return nil }
        if let (runnerID, projectId) = place.project {
            guard link.id == runnerID else { return nil }
            filter.projectId = projectId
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
