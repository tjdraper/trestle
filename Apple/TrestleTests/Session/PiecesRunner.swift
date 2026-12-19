import Foundation
import Synchronization
@testable import TrestleKit

/// A runner with one long session, `s1:1` to `s1:<count>`, that sends it in pieces of so many events
/// rather than bytes. Each event is a message of its own, `m_<number>`.
final class PiecesRunner: MessageTransport {
    static let sessionId = "claude:long"
    static let image = Data((0..<250_000).map { UInt8(truncatingIfNeeded: $0) })

    let messages: AsyncThrowingStream<[Data], any Error>
    private let continuation: AsyncThrowingStream<[Data], any Error>.Continuation
    private let count: Int
    private let tail: Int
    private let piece: Int
    private let sendsPieces: Bool
    private let state = Mutex(State())

    private struct State {
        var asked: [JSONValue] = []
        var held: [JSONValue] = []
        var holds = false
    }

    init(count: Int = 100, tail: Int = 10, piece: Int = 20, sendsPieces: Bool = true) {
        (self.count, self.tail, self.piece, self.sendsPieces) = (count, tail, piece, sendsPieces)
        (messages, continuation) = AsyncThrowingStream.makeStream()
    }

    /// The requests for what a session doesn't have yet, in order.
    var asked: [JSONValue] {
        state.withLock { $0.asked.filter { ["session/earlier", "session/part", "session/image"].contains($0.method) } }
    }

    var opens: [JSONValue] { state.withLock { $0.asked.filter { $0.method == "session/open" } } }

    /// Keeps the answers to those requests until `release`, as a slow link does.
    func hold() { state.withLock { $0.holds = true } }

    func release() {
        let held = state.withLock { state in
            defer { (state.holds, state.held) = (false, []) }
            return state.held
        }
        for request in held { answer(request) }
    }

    func notify(_ method: String, _ params: [String: JSONValue]) {
        var params = params
        params["sessionId"] = .string(Self.sessionId)
        deliver(["method": .string(method), "params": .object(params)])
    }

    /// The whole session again, with positions of its own.
    func reset() {
        var opened = opening("s2", tail: tail)
        opened["reason"] = .string("rewritten")
        notify("session/reset", opened)
        sendEnd("s2", tail: tail)
    }

    func send(_ message: Data) async throws {
        let request = try JSONValue(parsing: message)
        let holds = state.withLock { state in
            state.asked.append(request)
            let held = state.holds && ["session/earlier", "session/part", "session/image"].contains(request.method)
            if held { state.held.append(request) }
            return held
        }
        if !holds { answer(request) }
    }

    func close() {
        continuation.finish()
    }

    private func answer(_ request: JSONValue) {
        let params = request["params"] ?? .null
        switch request.method {
        case "session/open":
            let tail = sendsPieces ? params["tail"].flatMap { _ in tail } : nil
            var opened = opening("s1", tail: tail)
            opened["replay"] = .string("full")
            reply(request, .object(opened))
            sendEnd("s1", tail: tail)
        case "session/earlier":
            guard let end = number(params["before"]) else { return refuse(request, kind: "position") }
            let first = number(params["after"]).map { $0 + 1 } ?? 1
            let start = max(first, end - piece)
            reply(request, .object(["events": events(start..<end), "earlier": start > first ? position(start) : .null]))
        case "session/part":
            guard let before = number(params["before"]) else { return refuse(request, kind: "position") }
            var start = 1
            if let message = params["messageId"] {
                let found = (1..<before).first { .string("m_\($0)") == message }
                guard let found else { return refuse(request, kind: "message") }
                start = max(1, found - 2)
            }
            let end = min(before, start + piece)
            reply(request, .object([
                "events": events(start..<end), "earlier": start > 1 ? position(start) : .null, "reachesBefore": .bool(end == before),
            ]))
        case "session/image":
            guard case .number(let offset) = params["offset"], case .number(let limit) = params["limit"],
                  params["imageId"] == .string("s1:4:0") else { return refuse(request, kind: "image") }
            let part = Self.image.dropFirst(Int(offset)).prefix(Int(limit))
            reply(request, .object(["data": .string(Data(part).base64EncodedString()), "size": .number(Double(Self.image.count))]))
        default:
            reply(request, simple(request.method))
        }
    }

    private func simple(_ method: String?) -> JSONValue {
        switch method {
        case "hello":
            .object([
                "protocolVersion": .number(1), "signedIn": .bool(true), "runner": .object(["name": .string("Studio")]),
                "features": .array(sendsPieces ? [.string("pieces")] : []),
            ])
        case "runner/status": .object(["runner": .object(["name": .string("Studio")])])
        case "lines/list": .object(["lines": .array([])])
        case "settings/get":
            .object(["settings": .object([
                "allowRunners": .bool(false), "closeIdleSessionsAfter": .number(30),
                "listenAddresses": .array([]), "listenPort": .number(1),
            ])])
        case "devices/list": .object(["devices": .array([])])
        case "sessions/list": .object(["sessions": .array([])])
        case "projects/list": .object(["projects": .array([])])
        default: .object([:])
        }
    }

    private func opening(_ stream: String, tail: Int?) -> [String: JSONValue] {
        var opened: [String: JSONValue] = ["session": .object([
            "sessionId": .string(Self.sessionId), "lineId": .string("claude"), "cwd": .string("/Users/example"),
            "state": .string("waitingOnPerson"), "pinned": .bool(false),
        ])]
        if let tail, count > tail {
            opened["earlier"] = .string("\(stream):\(count - tail + 1)")
            opened["standing"] = .array([
                .object(["method": .string("session/event"), "params": .object([
                    "sessionId": .string(Self.sessionId), "position": .string("\(stream):2"),
                    "update": .object(["sessionUpdate": .string("usage_update"), "used": .number(52000), "size": .number(200_000)]),
                ])]),
                .object(["method": .string("permission/requested"), "params": .object([
                    "sessionId": .string(Self.sessionId), "position": .string("\(stream):3"), "permissionId": .string("pm_1"),
                    "request": .object(["options": .array([])]),
                ])]),
            ])
        }
        return opened
    }

    private func sendEnd(_ stream: String, tail: Int?) {
        let start = tail.map { max(1, count - $0 + 1) } ?? 1
        for number in start...count {
            notify("session/event", event(number, stream: stream))
        }
        notify("session/caughtUp", ["position": .string("\(stream):\(count)")])
    }

    private func events(_ range: Range<Int>) -> JSONValue {
        .array(range.map { number in
            var params = event(number, stream: "s1")
            params["sessionId"] = .string(Self.sessionId)
            return .object(["method": .string("session/event"), "params": .object(params)])
        })
    }

    private func event(_ number: Int, stream: String) -> [String: JSONValue] {
        ["position": .string("\(stream):\(number)"), "update": .object([
            "sessionUpdate": .string(number % 10 == 1 ? "user_message_chunk" : "agent_message_chunk"),
            "messageId": .string("m_\(number)"),
            "content": .object(["type": .string("text"), "text": .string("Message \(number).")]),
        ])]
    }

    private func position(_ number: Int) -> JSONValue { .string("s1:\(number)") }

    private func number(_ position: JSONValue?) -> Int? {
        guard case .string(let text) = position, text.hasPrefix("s1:") else { return nil }
        return Int(text.dropFirst(3))
    }

    private func reply(_ request: JSONValue, _ result: JSONValue) {
        deliver(["id": request["id"] ?? .null, "result": result])
    }

    private func refuse(_ request: JSONValue, kind: String) {
        deliver(["id": request["id"] ?? .null, "error": .object([
            "code": .number(1010), "message": .string("There's no such \(kind)."), "data": .object(["kind": .string(kind)]),
        ])])
    }

    private func deliver(_ message: [String: JSONValue]) {
        var message = message
        message["jsonrpc"] = .string("2.0")
        guard let data = try? JSONEncoder().encode(JSONValue.object(message)) else { return }
        continuation.yield([data])
    }
}

nonisolated extension JSONValue {
    var method: String? {
        if case .string(let method) = self["method"] { method } else { nil }
    }
}
