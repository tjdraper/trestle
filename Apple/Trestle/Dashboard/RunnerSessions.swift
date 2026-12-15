import Foundation
import Observation
import SwiftUI
import TrestleKit

/// One runner's projects and sessions, as it last listed them, kept current by
/// `sessions/changed`. They stay while the runner is unreachable, so the dashboard keeps showing
/// them.
@MainActor
@Observable
final class RunnerSessions {
    private(set) var projects: [Project] = []
    private(set) var byID: [String: SessionSummary] = [:]

    /// Lists everything, subscribing to changes from now on.
    func load(from connection: RunnerConnection) async throws {
        let sessions = try await connection.sessions(subscribe: true)
        projects = try await connection.projects()
        byID = Dictionary(sessions.map { ($0.sessionId, $0) }, uniquingKeysWith: { first, _ in first })
    }

    /// Returns true when a changed session is in a project this list doesn't have yet, such as one a
    /// terminal session just added.
    func apply(changed: [SessionSummary], removed: [String]) -> Bool {
        for session in changed {
            byID[session.sessionId] = session
        }
        for id in removed { byID[id] = nil }
        return changed.contains { session in session.projectId.map { project($0) == nil } ?? false }
    }

    func reloadProjects(from connection: RunnerConnection) async throws {
        projects = try await connection.projects()
    }

    /// The runner's whole list, from `projects/changed`.
    func replaceProjects(_ changed: [Project]) {
        projects = changed
    }

    /// The runner's favorites, in their order, since it lists them first.
    var favorites: [Project] { projects.filter { $0.favorite == true } }

    /// Moves favorites as a drag did, and returns their new order for the runner.
    func moveFavorites(from source: IndexSet, to destination: Int) -> [String] {
        var favorites = favorites
        favorites.move(fromOffsets: source, toOffset: destination)
        projects = favorites + projects.filter { $0.favorite != true }
        return favorites.map(\.projectId)
    }

    func project(_ id: String?) -> Project? {
        id.flatMap { id in projects.first { $0.projectId == id } }
    }
}
