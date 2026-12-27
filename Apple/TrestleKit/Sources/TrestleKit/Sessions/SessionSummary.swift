import Foundation

/// A session as lists show it, from `sessions/list`, `sessions/changed`, and search (spec §8).
public struct SessionSummary: Codable, Sendable, Equatable, Identifiable {
    public let sessionId: String
    public let lineId: String
    public let projectId: String?
    public let cwd: String
    /// The harness's title, or nil before the harness gives it one.
    public let title: String?
    public let updatedAt: Date?
    /// The runner's own value, read through `status`, since a newer runner may send one this
    /// client doesn't know.
    public let state: String
    /// When the turn under way started, by the runner's clock. Nil between turns, and from a runner
    /// older than this.
    public let turnStartedAt: Date?
    /// How its last turn ended, when it has ended one since the runner opened it.
    public let stopReason: String?
    /// How its last turn failed instead, when it did.
    public let error: ProtocolError?
    public let folderId: String?
    public let pinned: Bool
    /// Its last turn ended after a person last read it, or a person marked it unread. Nil from a
    /// runner older than read state.
    public let unread: Bool?
    /// A person archived it, and nothing has happened in it since.
    public let archived: Bool?
    public let imported: Bool?
    /// Where an imported session came from, for a person, such as Amp. Nil for a line's session.
    public let importedFrom: String?
    /// What the agent started that goes on after its turn and will wake it. Nil when there's none,
    /// and from a runner older than this.
    public let background: [BackgroundWork]?

    public var id: String { sessionId }

    public var status: SessionState { SessionState(state) }
}

/// Something the agent started that goes on after its turn, such as a command it ran in the
/// background, or a turn it started itself when one finished (spec §9).
public struct BackgroundWork: Codable, Sendable, Equatable {
    public let name: String
    /// The harness's kind, such as `shell`, or `turn` for a turn the agent started itself.
    public let taskType: String

    public var isOwnTurn: Bool { taskType == "turn" }
}

/// A session's state (spec §9).
public enum SessionState: Sendable, Equatable {
    case closed, idle, running, waitingOnPerson, heldByTerminal, unknown

    public init(_ text: String) {
        self = switch text {
        case "closed": .closed
        case "idle": .idle
        case "running": .running
        case "waitingOnPerson": .waitingOnPerson
        case "heldByTerminal": .heldByTerminal
        default: .unknown
        }
    }
}

/// A folder on a runner where sessions run (spec §7).
public struct Project: Codable, Sendable, Equatable, Identifiable {
    public let projectId: String
    public let path: String
    public let name: String
    public let sessionCount: Int
    public let updatedAt: Date?
    /// One of the runner's favorites, which `projects/list` gives first, in their order.
    public let favorite: Bool?
    /// The runner's own value, read through `folderAccess`.
    public let access: String?

    public var id: String { projectId }

    public enum FolderAccess: Sendable, Equatable {
        case readable
        /// The runner may not read the folder.
        case denied
        /// Reading the folder hasn't finished, which on a Mac means a privacy prompt nobody answered.
        case waiting
    }

    public var folderAccess: FolderAccess {
        switch access {
        case "denied": .denied
        case "waiting": .waiting
        default: .readable
        }
    }
}

/// Trestle's own folder for organizing a runner's sessions (spec §8).
public struct SessionFolder: Codable, Sendable, Equatable, Identifiable {
    public let folderId: String
    public let name: String

    public var id: String { folderId }
}

/// One session that matched a search, at its best matching message (spec §8).
public struct SearchHit: Codable, Sendable, Equatable {
    public struct Part: Codable, Sendable, Equatable {
        public let text: String
        public let match: Bool?
    }

    public let session: SessionSummary
    /// ACP's ID of the matching message, to open the session at, when the line gave it one.
    public let messageId: String?
    /// `user` or `agent`.
    public let role: String
    public let snippet: [Part]
}

/// What `sessions/list` and `sessions/search` narrow by. Every field is optional.
public struct SessionFilter: Encodable, Sendable, Equatable {
    public var projectId: String?
    public var lineId: String?
    public var folderId: String?
    public var state: String?
    /// Search only: the earliest `updatedAt`, inclusive.
    public var since: Date?
    /// Search only: the latest `updatedAt`, exclusive.
    public var until: Date?

    public init(
        projectId: String? = nil, lineId: String? = nil, folderId: String? = nil,
        state: String? = nil, since: Date? = nil, until: Date? = nil
    ) {
        self.projectId = projectId
        self.lineId = lineId
        self.folderId = folderId
        self.state = state
        self.since = since
        self.until = until
    }
}

/// The filter's fields sit beside the query, not under a key of their own.
private struct SearchParams: Encodable {
    let query: String
    let filter: SessionFilter
    let cursor: String?

    func encode(to encoder: any Encoder) throws {
        try filter.encode(to: encoder)
        var container = encoder.container(keyedBy: Keys.self)
        try container.encode(query, forKey: .query)
        try container.encodeIfPresent(cursor, forKey: .cursor)
    }

    private enum Keys: String, CodingKey { case query, cursor }
}

/// A page of a search's hits.
public struct SearchPage: Decodable, Sendable, Equatable {
    public let hits: [SearchHit]
    public let nextCursor: String?
    /// True while the runner is still reading sessions into its index, so a session that changed a
    /// moment ago may be missing.
    public let indexing: Bool?
}

extension RunnerConnection {
    public func projects() async throws -> [Project] {
        struct Answer: Decodable { let projects: [Project] }
        return try await call("projects/list", as: Answer.self).projects
    }

    public func addProject(path: String) async throws -> Project {
        struct Answer: Decodable { let project: Project }
        return try await call("projects/add", ["path": path], as: Answer.self).project
    }

    /// Adds a project to the end of the runner's favorites, or takes it out.
    public func organizeProject(_ projectId: String, favorite: Bool) async throws {
        try await call("projects/organize", ["projectId": JSONValue.string(projectId), "favorite": .bool(favorite)])
    }

    /// Puts the favorites in this order. The runner ignores any that isn't a favorite.
    public func orderFavorites(_ projectIds: [String]) async throws {
        try await call("projects/orderFavorites", ["projectIds": projectIds])
    }

    /// Every session the runner lists, reading every page. With `subscribe`, the runner sends this
    /// connection `sessions/changed` from then on, for every session.
    public func sessions(subscribe: Bool = false) async throws -> [SessionSummary] {
        struct Params: Encodable {
            let subscribe: Bool?
            let cursor: String?
        }
        struct Answer: Decodable {
            let sessions: [SessionSummary]
            let nextCursor: String?
        }
        var all: [SessionSummary] = []
        var cursor: String?
        repeat {
            let page = try await call(
                "sessions/list", Params(subscribe: subscribe && cursor == nil ? true : nil, cursor: cursor), as: Answer.self
            )
            all += page.sessions
            cursor = page.nextCursor
        } while cursor != nil
        return all
    }

    public func search(_ query: String, filter: SessionFilter = .init(), cursor: String? = nil) async throws -> SearchPage {
        try await call("sessions/search", SearchParams(query: query, filter: filter, cursor: cursor), as: SearchPage.self)
    }

    public func sessionFolders() async throws -> [SessionFolder] {
        struct Answer: Decodable { let folders: [SessionFolder] }
        return try await call("sessionFolders/list", as: Answer.self).folders
    }

    /// Makes a folder, or renames the one `folderId` names.
    public func saveSessionFolder(name: String, folderId: String? = nil) async throws -> SessionFolder {
        struct Answer: Decodable { let folder: SessionFolder }
        var params = ["name": name]
        params["folderId"] = folderId
        return try await call("sessionFolders/save", params, as: Answer.self).folder
    }

    /// Deletes a folder. Its sessions go back to no folder.
    public func deleteSessionFolder(_ folderId: String) async throws {
        try await call("sessionFolders/delete", ["folderId": folderId])
    }

    /// Moves a session to a folder, or out of every folder with `.some(nil)`, pins or unpins it,
    /// marks it read or unread, and archives or unarchives it. Whatever is left nil stays as it is.
    public func organize(
        sessionId: String, folderId: String?? = nil, pinned: Bool? = nil, read: Bool? = nil, archived: Bool? = nil
    ) async throws {
        var params: [String: JSONValue] = ["sessionId": .string(sessionId)]
        if let folderId { params["folderId"] = folderId.map(JSONValue.string) ?? .null }
        if let pinned { params["pinned"] = .bool(pinned) }
        if let read { params["read"] = .bool(read) }
        if let archived { params["archived"] = .bool(archived) }
        try await call("session/organize", params)
    }

    /// Sets the harness's title, so a terminal sees it too.
    public func setTitle(sessionId: String, title: String) async throws {
        try await call("session/setTitle", ["sessionId": sessionId, "title": title])
    }
}
