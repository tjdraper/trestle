import Foundation

/// One of a runner's lines, from `lines/list` and `line/changed` (spec §6).
public struct Line: Codable, Sendable, Equatable, Identifiable {
    public struct Icon: Codable, Sendable, Equatable {
        public let mimeType: String
        /// The image's bytes, in base64.
        public let data: String
    }

    public struct Harness: Codable, Sendable, Equatable {
        public let version: String?
        public let minimum: String?
        /// While the harness is missing, the login shell whose PATH the runner searched, such as zsh.
        public let loginShell: String?
        /// While the harness is missing, whether that shell couldn't be read, which on the Mac is
        /// usually the shell waiting on a privacy prompt nobody has answered.
        public let loginShellFailed: Bool?
        /// The harness's newest release, when it's newer than `version`.
        public let latest: String?
        /// Whether `updateHarness` can run the harness's own updater on the runner.
        public let updatable: Bool?
    }

    public struct Login: Codable, Sendable, Equatable {
        /// ACP's own value, read through `status`, since a line may send one this client doesn't know.
        public let state: String
        /// For display only, and never logged.
        public let accounts: [LoginAccount]?

        /// Whether the line is signed in with a subscription, whose session cost the harness still
        /// works out at API prices, which isn't what the subscription pays.
        public var isSubscription: Bool {
            accounts?.first { $0.active != false }?.kind == .subscription
        }

        public var status: LoginStatus {
            switch state {
            case "authenticated": .authenticated
            case "unauthenticated": .unauthenticated
            case "not_required": .notRequired
            default: .unknown
            }
        }
    }

    public enum State: Sendable, Equatable {
        case starting, running, restarting, crashed, harnessMissing, harnessTooOld, unknown
    }

    public let lineId: String
    public let name: String
    public let icon: Icon?
    /// The runner's own value, read through `status`.
    public let state: String
    public let harness: Harness?
    public let capabilities: JSONValue?
    public let login: Login?
    public let oversight: Oversight?
    /// Slash commands, without the `/`, that change settings, so a prompt starting with one needs a
    /// person (spec §5).
    public let settingsCommands: [String]?
    public let offered: LineOffers?
    /// The harness's usage limits, as the line last reported them through ACP's `quota/status`.
    public let quota: Quota?

    public var id: String { lineId }

    /// Whether the runner needs a person to send this prompt, by its first text.
    public func needsPerson(toSend text: String) -> Bool {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard trimmed.hasPrefix("/") else { return false }
        let name = trimmed.dropFirst().prefix { $0 != " " && $0 != "\n" }
        return settingsCommands?.contains(String(name)) ?? false
    }

    /// Whether a person's prompt during a turn goes into it, which the harness reads at its next
    /// step, instead of waiting for the turn to end (spec §9).
    public var canSteer: Bool {
        capabilities?["steer"] == .bool(true)
    }

    public var status: State {
        switch state {
        case "starting": .starting
        case "running": .running
        case "restarting": .restarting
        case "crashed": .crashed
        case "harnessMissing": .harnessMissing
        case "harnessTooOld": .harnessTooOld
        default: .unknown
        }
    }
}

/// ACP's quota status, passed through by the runner (spec §6). ACP's own values are strings, read
/// through `isExhausted` and `isExceeded`, since a line may send one this client doesn't know.
public struct Quota: Codable, Sendable, Equatable {
    public struct Pool: Codable, Sendable, Equatable {
        public let poolId: String
        public let label: String?
        public let state: String?
        public let meters: [Meter]

        public var isExhausted: Bool { state == "exhausted" }
    }

    public struct Meter: Codable, Sendable, Equatable {
        public let meterId: String
        public let label: String?
        public let resetsAt: Date?
        public let status: String?

        public var isExceeded: Bool { status == "exceeded" }
    }

    public let pools: [Pool]
}

public struct LoginAccount: Codable, Sendable, Equatable {
    public enum Kind: Sendable, Equatable {
        case subscription, apiKey, other
    }

    public let label: String
    public let active: Bool?
    private let meta: LoginAccountMeta?

    /// What the Claude adapter says the login is. Other harnesses don't say, so it's nil for them.
    public var kind: Kind? {
        switch meta?.claudeCode?.kind {
        case nil: nil
        case "account": .subscription
        case "api_key": .apiKey
        default: .other
        }
    }

    private enum CodingKeys: String, CodingKey {
        case label, active
        case meta = "_meta"
    }
}

/// The part of an account's `_meta` the Claude adapter fills in.
private struct LoginAccountMeta: Codable, Sendable, Equatable {
    let claudeCode: ClaudeCodeAccount?
}

private struct ClaudeCodeAccount: Codable, Sendable, Equatable {
    let kind: String?
}

public enum LoginStatus: Sendable, Equatable {
    case authenticated, unauthenticated, notRequired, unknown
}

/// What a line's login command asks, from `line/login/prompt` (spec §6).
public struct LoginPrompt: Codable, Sendable, Equatable {
    public let loginId: String
    public let text: String
    /// A link to offer to open in the browser, when the command printed one.
    public let url: String?
    public let expectsInput: Bool?
}

/// How a line's login ended, from `line/login/finished`.
public struct LoginFinished: Codable, Sendable, Equatable {
    public let loginId: String
    /// `succeeded`, `failed`, or `cancelled`.
    public let outcome: String
    public let error: ProtocolError?
}

extension RunnerConnection {
    public func lines() async throws -> [Line] {
        struct Answer: Decodable { let lines: [Line] }
        return try await call("lines/list", as: Answer.self).lines
    }

    /// Starts the line's login command on the runner. Its prompts and how it ends come as
    /// notifications to this connection.
    public func startLogin(lineId: String) async throws -> String {
        struct Answer: Decodable { let loginId: String }
        return try await call("line/login/start", ["lineId": lineId], as: Answer.self).loginId
    }

    /// Passes one line a person typed, such as a code, to the login command.
    public func sendLoginInput(loginId: String, text: String) async throws {
        try await call("line/login/input", ["loginId": loginId, "text": text])
    }

    public func cancelLogin(loginId: String) async throws {
        try await call("line/login/cancel", ["loginId": loginId])
    }

    /// Runs the harness's own updater on the runner, such as `claude update`, and answers the
    /// harness once the runner has read its version again. Only a person's choice calls this.
    public func updateHarness(lineId: String) async throws -> Line.Harness {
        struct Params: Encodable {
            let lineId: String
            let byPerson = true
        }
        struct Answer: Decodable { let harness: Line.Harness }
        return try await call("line/harness/update", Params(lineId: lineId), as: Answer.self).harness
    }
}
