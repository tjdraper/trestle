import Foundation

/// The answer to `session/new` and `session/open` (spec §9). The session's content follows as
/// notifications.
public struct OpenedSession: Decodable, Sendable, Equatable {
    public let session: SessionSummary
    /// `full` when the content comes from the start, or `resumed` after `after`.
    public let replay: String
    /// ACP's answer to opening the session, passed through: its modes, models, and config options.
    public let acp: JSONValue?
}

/// One of ACP's session updates, from `session/event` (spec §9).
public struct SessionEvent: Codable, Sendable, Equatable {
    public let sessionId: String
    public let position: String
    /// ACP's `SessionUpdate`, exactly as the line sent it.
    public let update: JSONValue
    /// The subagent's ACP session ID, when the update belongs to one.
    public let subagent: String?

    /// The update's `sessionUpdate`, such as `agent_message_chunk`.
    public var kind: String? {
        if case .string(let kind) = update["sessionUpdate"] { kind } else { nil }
    }
}

extension SessionEvent {
    /// Read straight from a notification's parameters, since a replay holds thousands of them and
    /// decoding each again with `JSONDecoder` would cost more than the rest of opening a session.
    init?(_ params: JSONValue) {
        guard case .string(let sessionId) = params["sessionId"], case .string(let position) = params["position"],
              let update = params["update"] else { return nil }
        let subagent: String?
        switch params["subagent"] {
        case .string(let value): subagent = value
        case nil, .null: subagent = nil
        default: return nil
        }
        self.init(sessionId: sessionId, position: position, update: update, subagent: subagent)
    }

    /// The event as the runner sent it, to pass along without encoding it again.
    public var params: JSONValue {
        var fields: [String: JSONValue] = ["sessionId": .string(sessionId), "position": .string(position), "update": update]
        if let subagent { fields["subagent"] = .string(subagent) }
        return .object(fields)
    }
}

/// A session's state changing, from `session/state` (spec §9).
public struct SessionStateChange: Decodable, Sendable, Equatable {
    public let sessionId: String
    public let state: String
    public let stopReason: String?
    public let error: ProtocolError?
    public let canTakeOver: Bool?
    public let queued: Int?
    public let deleted: Bool?

    public var status: SessionState { SessionState(state) }
}

extension RunnerConnection {
    /// Starts a session in `cwd` and follows it.
    public func newSession(lineId: String, cwd: String) async throws -> OpenedSession {
        try await call("session/new", ["lineId": lineId, "cwd": cwd], as: OpenedSession.self)
    }

    /// Follows a session. `readOnly` follows it without opening it in its line, so a terminal can
    /// still resume it. `after` is the last position a follower has, when it follows again after
    /// reconnecting, which sends only what it missed and leaves a mark as unread. `reading` is false
    /// while nobody looks at the session, such as in a tab behind another, so it stays unread.
    public func openSession(
        _ sessionId: String, readOnly: Bool = false, after: String? = nil, reading: Bool = true
    ) async throws -> OpenedSession {
        var params: [String: JSONValue] = ["sessionId": .string(sessionId)]
        if readOnly { params["readOnly"] = .bool(true) }
        if !reading { params["reading"] = .bool(false) }
        if let after { params["after"] = .string(after) }
        return try await call("session/open", params, as: OpenedSession.self)
    }

    /// Opens a session a terminal had, once its state says `canTakeOver`. The runner then sends the
    /// session again from the start with `session/reset`.
    public func takeOver(_ sessionId: String) async throws {
        try await call("session/takeOver", ["sessionId": sessionId])
    }

    public func unfollow(_ sessionId: String) async throws {
        try await call("session/unfollow", ["sessionId": sessionId])
    }

    /// Starting to read a session it follows reads it, as opening it does.
    public func setReading(_ sessionId: String, _ reading: Bool) async throws {
        try await call("session/setReading", ["sessionId": .string(sessionId), "reading": .bool(reading)] as [String: JSONValue])
    }

    /// Deletes the session in its harness, with its attachments. Ask a person to confirm first.
    public func deleteSession(_ sessionId: String) async throws {
        try await call("session/delete", ["sessionId": sessionId])
    }

    /// Sends a text prompt. The runner drops one sent again with the same key, such as after the
    /// connection dropped, so a retry passes the key the first try used.
    public func prompt(sessionId: String, text: String, idempotencyKey: String = UUID().uuidString) async throws {
        struct Params: Encodable {
            let sessionId: String
            let idempotencyKey: String
            let prompt: [[String: String]]
        }
        try await call("session/prompt", Params(
            sessionId: sessionId, idempotencyKey: idempotencyKey, prompt: [["type": "text", "text": text]]
        ))
    }
}
