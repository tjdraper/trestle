import Foundation
import TrestleKit

/// Pins and renames sessions on whichever runners they belong to.
@MainActor
enum SessionOrganizer {
    static func pin(_ items: [SessionItem], _ pinned: Bool) async throws {
        for item in items {
            try await connection(of: item.link).organize(sessionId: item.summary.sessionId, pinned: pinned)
        }
    }

    /// Sets the harness's title, so the session has it in a terminal too (§6 of the plan).
    static func rename(_ item: SessionItem, to title: String) async throws {
        try await connection(of: item.link).setTitle(sessionId: item.summary.sessionId, title: title)
    }

    private static func connection(of link: RunnerLink) throws -> RunnerConnection {
        guard let connection = link.connection else { throw ConnectionError.closed }
        return connection
    }
}
