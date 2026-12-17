import Foundation

/// A runner's settings, from `settings/get` and `settings/changed` (spec §6).
public struct RunnerSettings: Codable, Sendable, Equatable {
    public var allowRunners: Bool
    /// Whether the runner warns before a build of the app a paired device runs expires, or nil
    /// from a runner older than the warnings.
    public var buildExpiryWarnings: Bool?
    public var closeIdleSessionsAfter: Int
    /// IP addresses, or `["all"]` alone for every address the computer has.
    public var listenAddresses: [String]
    public var listenPort: Int

    public init(
        allowRunners: Bool, buildExpiryWarnings: Bool? = nil, closeIdleSessionsAfter: Int, listenAddresses: [String], listenPort: Int
    ) {
        self.allowRunners = allowRunners
        self.buildExpiryWarnings = buildExpiryWarnings
        self.closeIdleSessionsAfter = closeIdleSessionsAfter
        self.listenAddresses = listenAddresses
        self.listenPort = listenPort
    }
}

/// A device paired with a runner, from `devices/list` and `pairing/completed` (spec §12).
public struct Device: Codable, Sendable, Equatable, Identifiable {
    public let deviceId: String
    public let name: String
    /// `app`, `cli`, or `runner`.
    public let kind: String
    public let platform: String?
    public let pairedAt: Date?
    public let lastSeenAt: Date?
    /// True for the device on this connection.
    public let current: Bool?
    /// The build it last signed in with, or nil when it reported none.
    public let app: AppBuild?

    public var id: String { deviceId }
}

/// The space attachments saved on a runner take, from `attachments/usage` (spec §11).
public struct AttachmentUsage: Codable, Sendable, Equatable {
    public let files: Int
    public let bytes: Int64
}

/// A runner this runner paired with to drive its sessions, from `runners/list` (spec §12).
public struct PairedPeer: Codable, Sendable, Equatable, Identifiable {
    public let name: String
    public let addresses: [String]
    public let pairedAt: Date?

    public var id: String { name.lowercased() }
}

extension RunnerConnection {
    public func settings() async throws -> RunnerSettings {
        struct Answer: Decodable { let settings: RunnerSettings }
        return try await call("settings/get", as: Answer.self).settings
    }

    /// Changes the runner's settings to `settings`, sending only what differs from `current`.
    /// Turning `allowRunners` on needs a person, so only a person's choice in the app calls this.
    public func updateSettings(_ settings: RunnerSettings, from current: RunnerSettings) async throws -> RunnerSettings {
        var changed: [String: JSONValue] = [:]
        if settings.allowRunners != current.allowRunners { changed["allowRunners"] = .bool(settings.allowRunners) }
        if let warn = settings.buildExpiryWarnings, warn != current.buildExpiryWarnings {
            changed["buildExpiryWarnings"] = .bool(warn)
        }
        if settings.closeIdleSessionsAfter != current.closeIdleSessionsAfter {
            changed["closeIdleSessionsAfter"] = .number(Double(settings.closeIdleSessionsAfter))
        }
        if settings.listenAddresses != current.listenAddresses {
            changed["listenAddresses"] = .array(settings.listenAddresses.map(JSONValue.string))
        }
        if settings.listenPort != current.listenPort { changed["listenPort"] = .number(Double(settings.listenPort)) }
        guard !changed.isEmpty else { return current }

        struct Params: Encodable {
            let settings: [String: JSONValue]
            let byPerson: Bool?
        }
        struct Answer: Decodable { let settings: RunnerSettings }
        let byPerson: Bool? = settings.allowRunners && !current.allowRunners ? true : nil
        return try await call("settings/update", Params(settings: changed, byPerson: byPerson), as: Answer.self).settings
    }

    public func attachmentUsage() async throws -> AttachmentUsage {
        try await call("attachments/usage", as: AttachmentUsage.self)
    }

    /// Deletes every attachment file saved before `date`.
    public func clearAttachments(before date: Date) async throws -> AttachmentUsage {
        try await call("attachments/clear", ["before": date.formatted(.iso8601)], as: AttachmentUsage.self)
    }

    /// The runners this one paired with, which only the Unix socket answers.
    public func pairedPeers() async throws -> [PairedPeer] {
        struct Answer: Decodable { let runners: [PairedPeer] }
        return try await call("runners/list", as: Answer.self).runners
    }

    /// Pairs this runner with another, from a code that other runner opened for a runner.
    public func pairPeer(code: String) async throws -> PairedPeer {
        struct Answer: Decodable { let runner: PairedPeer }
        return try await call("runners/pair", ["code": code], as: Answer.self).runner
    }

    public func forgetPeer(name: String) async throws {
        try await call("runners/forget", ["name": name])
    }
}

/// A folder on a runner's computer, from `files/browse` (spec §7).
public struct BrowsedFolder: Codable, Sendable, Equatable {
    public struct Entry: Codable, Sendable, Equatable {
        public let name: String
        public let path: String
    }

    public let path: String
    public let parent: String?
    public let folders: [Entry]
}

/// A file or folder in a project, from `files/search` (spec §7).
public struct ProjectFile: Codable, Sendable, Equatable, Identifiable {
    /// Relative to the folder searched.
    public let path: String
    public let folder: Bool

    public var id: String { path }
}

extension RunnerConnection {
    /// Up to 50 files and folders in the folder `path` whose relative paths match `query`, best first.
    public func searchFiles(in path: String, matching query: String) async throws -> [ProjectFile] {
        struct Answer: Decodable { let files: [ProjectFile] }
        return try await call("files/search", ["path": path, "query": query], as: Answer.self).files
    }

    /// Lists the folders in `path` on the runner's computer, or in its home folder without one.
    public func browse(_ path: String? = nil) async throws -> BrowsedFolder {
        try await call("files/browse", path.map { ["path": $0] } ?? [:], as: BrowsedFolder.self)
    }
}

/// What a runner says about itself, from `runner/status` (spec §6).
public struct RunnerStatus: Codable, Sendable, Equatable {
    public let name: String
    public let version: String?
    /// The build of the app or package carrying the runner, which goes up with every release, and
    /// nil outside one.
    public let build: String?
    // The protocol's own name for the operating system.
    // swiftlint:disable:next identifier_name
    public let os: String?
    public let arch: String?
    /// The path of the Trestle.app carrying the runner, on a Mac.
    public let app: String?
    /// Failed pairing attempts in the last 24 hours, since the runner last started.
    public let pairingFailures: PairingFailures?
}

public struct PairingFailures: Codable, Sendable, Equatable {
    public let count: Int
    public let latest: Date
}

extension RunnerConnection {
    public func status() async throws -> RunnerStatus {
        struct Answer: Decodable { let runner: RunnerStatus }
        return try await call("runner/status", as: Answer.self).runner
    }

    /// Restarts the runner once the turns under way end, and answers how many are. The runner then
    /// closes this connection.
    public func restartRunner() async throws -> Int {
        struct Answer: Decodable { let turnsRunning: Int }
        return try await call("runner/restart", as: Answer.self).turnsRunning
    }
}
