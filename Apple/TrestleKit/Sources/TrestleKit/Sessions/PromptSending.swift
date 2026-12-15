import Foundation

/// One part of a prompt, as ACP content (spec §9).
public enum PromptBlock: Encodable, Sendable, Equatable {
    case text(String)
    /// A file the agent opens itself: a project file's `file://` URI for an @-mention, or an upload's
    /// `trestle-attachment:` URI (spec §11).
    case resourceLink(uri: String, name: String)

    private enum Keys: String, CodingKey { case type, text, uri, name }

    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: Keys.self)
        switch self {
        case .text(let text):
            try container.encode("text", forKey: .type)
            try container.encode(text, forKey: .text)
        case .resourceLink(let uri, let name):
            try container.encode("resource_link", forKey: .type)
            try container.encode(uri, forKey: .uri)
            try container.encode(name, forKey: .name)
        }
    }
}

extension RunnerConnection {
    /// Sends a text prompt. The runner drops one sent again with the same key, such as after the
    /// connection dropped, so a retry passes the key the first try used.
    public func prompt(sessionId: String, text: String, idempotencyKey: String = UUID().uuidString) async throws {
        try await prompt(sessionId: sessionId, content: [.text(text)], idempotencyKey: idempotencyKey)
    }

    /// Sends a prompt, answering true when the runner queued it behind the turn under way. `byPerson`
    /// is only for a prompt a person sent that starts with one of the line's settings commands
    /// (spec §5).
    @discardableResult
    public func prompt(
        sessionId: String, content: [PromptBlock], byPerson: Bool = false, idempotencyKey: String = UUID().uuidString
    ) async throws -> Bool {
        struct Params: Encodable {
            let sessionId: String
            let idempotencyKey: String
            let prompt: [PromptBlock]
            let byPerson: Bool?
        }
        struct Answer: Decodable { let queued: Bool? }
        let answer = try await call("session/prompt", Params(
            sessionId: sessionId, idempotencyKey: idempotencyKey, prompt: content, byPerson: byPerson ? true : nil
        ), as: Answer.self)
        return answer.queued ?? false
    }

    /// Ends the turn under way. Prompts queued behind it stay queued.
    public func cancel(_ sessionId: String) async throws {
        try await call("session/cancel", ["sessionId": sessionId])
    }

    /// `byPerson` is only for a change a person chose and confirmed in the app's own interface, when
    /// it lowers oversight (spec §5).
    public func setMode(sessionId: String, modeId: String, byPerson: Bool = false) async throws {
        var params: [String: JSONValue] = ["sessionId": .string(sessionId), "modeId": .string(modeId)]
        if byPerson { params["byPerson"] = .bool(true) }
        try await call("session/setMode", params)
    }

    /// `byPerson` is only for a change a person chose and confirmed in the app's own interface, when
    /// it lowers oversight (spec §5).
    public func setOption(sessionId: String, configId: String, value: String, byPerson: Bool = false) async throws {
        var params: [String: JSONValue] = [
            "sessionId": .string(sessionId), "configId": .string(configId), "value": .string(value),
        ]
        if byPerson { params["byPerson"] = .bool(true) }
        try await call("session/setOption", params)
    }
}
