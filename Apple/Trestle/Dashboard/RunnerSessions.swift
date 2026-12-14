import Foundation
import Observation
import TrestleKit

/// One runner's projects, session folders, and sessions, as it last listed them, kept current by
/// `sessions/changed`. They stay while the runner is unreachable, so the dashboard keeps showing
/// them.
@MainActor
@Observable
final class RunnerSessions {
    private(set) var projects: [Project] = []
    private(set) var folders: [SessionFolder] = []
    private(set) var byID: [String: SessionSummary] = [:]
    /// Sessions this app saw working that have since stopped. The runner's `stopReason` says the
    /// same only while it has the session open, and a turn a terminal ran has none.
    private(set) var stoppedWhileWatched: Set<String> = []

    /// Lists everything, subscribing to changes from now on.
    func load(from connection: RunnerConnection) async throws {
        let sessions = try await connection.sessions(subscribe: true)
        projects = try await connection.projects()
        folders = try await connection.sessionFolders()
        let listed = Dictionary(sessions.map { ($0.sessionId, $0) }, uniquingKeysWith: { first, _ in first })
        for session in listed.values { noteStop(session) }
        byID = listed
    }

    /// Returns true when a changed session is in a project this list doesn't have yet, such as one a
    /// terminal session just added.
    func apply(changed: [SessionSummary], removed: [String]) -> Bool {
        for session in changed {
            noteStop(session)
            byID[session.sessionId] = session
        }
        for id in removed { byID[id] = nil }
        return changed.contains { session in session.projectId.map { project($0) == nil } ?? false }
    }

    private func noteStop(_ session: SessionSummary) {
        if session.status.isWorking {
            stoppedWhileWatched.remove(session.sessionId)
        } else if byID[session.sessionId]?.status.isWorking == true {
            stoppedWhileWatched.insert(session.sessionId)
        }
    }

    func reloadProjects(from connection: RunnerConnection) async throws {
        projects = try await connection.projects()
    }

    func reloadFolders(from connection: RunnerConnection) async throws {
        folders = try await connection.sessionFolders()
    }

    func project(_ id: String?) -> Project? {
        id.flatMap { id in projects.first { $0.projectId == id } }
    }

    func folder(_ id: String?) -> SessionFolder? {
        id.flatMap { id in folders.first { $0.folderId == id } }
    }

    func folder(named name: String) -> SessionFolder? {
        folders.first { $0.name.localizedCaseInsensitiveCompare(name) == .orderedSame }
    }
}

extension SessionState {
    /// A turn is under way, here or in a terminal.
    var isWorking: Bool {
        self == .running || self == .waitingOnPerson || self == .heldByTerminal
    }
}
