import Foundation
import TrestleKit

/// Pins, renames, and moves sessions, and keeps folders, on whichever runners they belong to.
/// Folders belong to each runner, and the dashboard shows them by name, so a folder is made on a
/// runner the first time one of its sessions moves there.
@MainActor
enum SessionOrganizer {
    static func pin(_ items: [SessionItem], _ pinned: Bool) async throws {
        for item in items {
            try await connection(of: item.link).organize(sessionId: item.summary.sessionId, pinned: pinned)
        }
    }

    /// Moves the sessions into the folder named `name` on their runners, or out of every folder.
    static func move(_ items: [SessionItem], toFolderNamed name: String?) async throws {
        for item in items {
            let connection = try connection(of: item.link)
            var folderId: String?
            if let name {
                folderId = try await folder(named: name, on: item.link, connection: connection).folderId
            }
            try await connection.organize(sessionId: item.summary.sessionId, folderId: .some(folderId))
        }
    }

    /// Sets the harness's title, so the session has it in a terminal too (§6 of the plan).
    static func rename(_ item: SessionItem, to title: String) async throws {
        try await connection(of: item.link).setTitle(sessionId: item.summary.sessionId, title: title)
    }

    /// Makes the folder on every connected runner, so it shows before any session is in it.
    static func makeFolder(named name: String, on links: [RunnerLink]) async throws {
        for link in links where link.connection != nil {
            _ = try await folder(named: name, on: link, connection: connection(of: link))
        }
    }

    static func renameFolder(_ name: String, to newName: String, on links: [RunnerLink]) async throws {
        for link in links {
            guard let folder = link.sessions.folder(named: name) else { continue }
            let connection = try connection(of: link)
            _ = try await connection.saveSessionFolder(name: newName, folderId: folder.folderId)
            try await link.sessions.reloadFolders(from: connection)
        }
    }

    /// Deletes the folder on every runner. Its sessions go back to no folder.
    static func deleteFolder(_ name: String, on links: [RunnerLink]) async throws {
        for link in links {
            guard let folder = link.sessions.folder(named: name) else { continue }
            let connection = try connection(of: link)
            try await connection.deleteSessionFolder(folder.folderId)
            try await link.sessions.reloadFolders(from: connection)
        }
    }

    private static func folder(named name: String, on link: RunnerLink, connection: RunnerConnection) async throws -> SessionFolder {
        if let folder = link.sessions.folder(named: name) { return folder }
        let folder = try await connection.saveSessionFolder(name: name)
        try await link.sessions.reloadFolders(from: connection)
        return folder
    }

    private static func connection(of link: RunnerLink) throws -> RunnerConnection {
        guard let connection = link.connection else { throw ConnectionError.closed }
        return connection
    }
}
