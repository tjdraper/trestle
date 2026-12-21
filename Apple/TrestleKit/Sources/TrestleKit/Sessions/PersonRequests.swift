import Foundation

/// Who answered a permission request or form, by the device's name.
public struct AnsweredBy: Codable, Sendable, Equatable {
    public let name: String
}

/// A line asking a person to allow a tool call, from `permission/requested` (spec §10).
public struct PermissionRequest: Codable, Sendable, Equatable {
    public let sessionId: String
    public let position: String?
    public let permissionId: String
    /// ACP's `session/request_permission` parameters without `sessionId`.
    public let request: JSONValue
    public let subagent: String?
}

/// From `permission/resolved`. `answeredBy` is nil when the request was cancelled.
public struct PermissionResolution: Codable, Sendable, Equatable {
    public let sessionId: String
    public let position: String?
    public let permissionId: String
    /// ACP's `RequestPermissionOutcome`.
    public let outcome: JSONValue?
    public let answeredBy: AnsweredBy?
}

/// ACP's elicitation, from `form/requested`. A form outside any session, such as an MCP server's
/// login, has `lineId` in place of `sessionId`.
public struct FormRequest: Codable, Sendable, Equatable {
    public let sessionId: String?
    public let lineId: String?
    public let position: String?
    public let formId: String
    /// ACP's `elicitation/create` parameters without `sessionId`.
    public let request: JSONValue
    public let subagent: String?
}

/// From `form/resolved`. `completed` is ACP's `elicitation/complete` for a URL form, with no response.
public struct FormResolution: Codable, Sendable, Equatable {
    public let sessionId: String?
    public let lineId: String?
    public let position: String?
    public let formId: String
    /// ACP's `{"action", "content"}`.
    public let response: JSONValue?
    public let answeredBy: AnsweredBy?
    public let completed: Bool?
}

extension RunnerConnection {
    /// Answers a permission request. Only for a choice a person made in the app's own interface
    /// (spec §5).
    public func answerPermission(_ permissionId: String, optionId: String) async throws {
        let params: [String: JSONValue] = [
            "permissionId": .string(permissionId),
            "outcome": .object(["outcome": .string("selected"), "optionId": .string(optionId)]),
            "byPerson": .bool(true),
        ]
        try await call("permission/answer", params)
    }

    /// The forms outside any session the runner's lines are still waiting on, oldest first, such as
    /// one asked while this device wasn't connected.
    public func lineForms() async throws -> [FormRequest] {
        struct Listed: Decodable { let forms: [FormRequest] }
        return try await call("lineForms/list", as: Listed.self).forms
    }

    /// Answers a form with ACP's `action`, `accept`, `decline`, or `cancel`, and the content when it
    /// accepts. Only for a choice a person made in the app's own interface (spec §5).
    public func answerForm(_ formId: String, action: String, content: [String: JSONValue]? = nil) async throws {
        var response: [String: JSONValue] = ["action": .string(action)]
        if let content { response["content"] = .object(content) }
        let params: [String: JSONValue] = ["formId": .string(formId), "response": .object(response), "byPerson": .bool(true)]
        try await call("form/answer", params)
    }
}
