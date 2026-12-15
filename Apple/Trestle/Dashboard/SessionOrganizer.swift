import Foundation
import TrestleKit

/// Organizes sessions and projects on whichever runners they belong to. Pins, read state, archive,
/// and favorites are kept on the runner, so every device sees the same (§6 of the plan).
@MainActor
enum SessionOrganizer {
    static func pin(_ items: [SessionItem], _ pinned: Bool) async throws {
        for item in items {
            try await connection(of: item.link).organize(sessionId: item.summary.sessionId, pinned: pinned)
        }
    }

    /// Marking a session unread keeps it so until someone opens it again, on any device.
    static func markRead(_ items: [SessionItem], _ read: Bool) async throws {
        for item in items {
            try await connection(of: item.link).organize(sessionId: item.summary.sessionId, read: read)
        }
    }

    static func archive(_ items: [SessionItem], _ archived: Bool) async throws {
        for item in items {
            try await connection(of: item.link).organize(sessionId: item.summary.sessionId, archived: archived)
        }
    }

    /// Deletes each session in its harness, once a person confirmed it.
    static func delete(_ items: [SessionItem]) async throws {
        for item in items {
            try await connection(of: item.link).deleteSession(item.summary.sessionId)
        }
    }

    /// Sets the harness's title, so the session has it in a terminal too (§6 of the plan).
    static func rename(_ item: SessionItem, to title: String) async throws {
        try await connection(of: item.link).setTitle(sessionId: item.summary.sessionId, title: title)
    }

    static func favorite(_ project: Project, on link: RunnerLink, _ favorite: Bool) async throws {
        try await connection(of: link).organizeProject(project.projectId, favorite: favorite)
    }

    /// Moves a runner's favorites as a drag did, showing the new order before the runner answers.
    static func moveFavorites(on link: RunnerLink, from source: IndexSet, to destination: Int) async throws {
        let order = link.sessions.moveFavorites(from: source, to: destination)
        try await connection(of: link).orderFavorites(order)
    }

    private static func connection(of link: RunnerLink) throws -> RunnerConnection {
        guard let connection = link.connection else { throw ConnectionError.closed }
        return connection
    }
}
