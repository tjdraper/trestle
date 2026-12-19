import Foundation

/// Some of a session from before what a client has, from `session/earlier` and `session/part`
/// (spec §9, In pieces).
public struct SessionPiece: Sendable, Equatable {
    /// Each `{method, params}`, oldest first, as the notification the runner would have sent.
    public let events: [JSONValue]
    /// The position of the first event when more come before it, or nil.
    public let earlier: String?
    /// For `session/part`: nothing lies between the last event and the position asked before.
    public let reachesBefore: Bool

    public init(events: [JSONValue], earlier: String?, reachesBefore: Bool = true) {
        self.events = events
        self.earlier = earlier
        self.reachesBefore = reachesBefore
    }

    /// Read straight from the answer, as `SessionEvent` is, since a piece holds hundreds of events.
    init?(_ answer: JSONValue) {
        guard case .array(let events) = answer["events"] else { return nil }
        let earlier: String? = if case .string(let position) = answer["earlier"] { position } else { nil }
        self.init(events: events, earlier: earlier, reachesBefore: answer["reachesBefore"] != .bool(false))
    }
}

/// A notification from before the part of a session the runner sent that still holds, from
/// `standing`.
public struct StandingNotification: Decodable, Sendable, Equatable {
    let method: String
    let params: JSONValue

    public var notification: RunnerNotification { RunnerNotification(method: method, params: params) }
}

extension RunnerConnection {
    /// The events just before `before`, about `limit` bytes of them, and none up to `after`.
    public func earlierPiece(of sessionId: String, before: String, after: String? = nil, limit: Int) async throws -> SessionPiece {
        var params: [String: JSONValue] = [
            "sessionId": .string(sessionId), "before": .string(before), "limit": .number(Double(limit)),
        ]
        if let after { params["after"] = .string(after) }
        return try await piece("session/earlier", params)
    }

    /// The events around a message somewhere before `before`, or the start of the session without one.
    public func part(of sessionId: String, around messageId: String?, before: String, limit: Int) async throws -> SessionPiece {
        var params: [String: JSONValue] = [
            "sessionId": .string(sessionId), "before": .string(before), "limit": .number(Double(limit)),
        ]
        if let messageId { params["messageId"] = .string(messageId) }
        return try await piece("session/part", params)
    }

    /// Some of the bytes of an image the runner left out of the session, and how many it has in all.
    public func imagePart(of sessionId: String, imageId: String, offset: Int, limit: Int) async throws -> (data: Data, size: Int) {
        let answer = try await call("session/image", [
            "sessionId": .string(sessionId), "imageId": .string(imageId),
            "offset": .number(Double(offset)), "limit": .number(Double(limit)),
        ] as [String: JSONValue])
        guard case .string(let text) = answer["data"], let data = Data(base64Encoded: text), !data.isEmpty,
              case .number(let size) = answer["size"], offset + data.count <= Int(size) else { throw ConnectionError.malformed }
        return (data, Int(size))
    }

    private func piece(_ method: String, _ params: [String: JSONValue]) async throws -> SessionPiece {
        guard let piece = SessionPiece(try await call(method, params)) else { throw ConnectionError.malformed }
        return piece
    }
}
