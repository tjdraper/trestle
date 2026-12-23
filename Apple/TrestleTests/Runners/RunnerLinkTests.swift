import Foundation
import os
import Testing
@testable import Trestle
@testable import TrestleKit

/// How a window's session gets its content when the runner's answer and the whole replay arrive
/// together, as a small session's do.
@MainActor
struct RunnerLinkTests {
    private let hello = ClientHello(name: "Trestle", version: "0.1.0", platform: "macOS")

    /// Many at once, since the answer and the replay could reach the follower in either order.
    @Test func sessionsWhoseReplayArrivesWithTheAnswerShowAllOfIt() async throws {
        // Arrange
        let link = RunnerLink(local: "Studio")
        link.start(adopting: try await RunnerConnection.open(ReplayingTransport(), hello: hello))
        try await waitUntil { link.status == .connected }

        // Act
        let followers = (0..<100).map { link.follow("claude:\($0)", for: UUID()) }
        try? await waitUntil { followers.allSatisfy { $0.isCaughtUp && $0.runnerReads != nil } }

        // Assert
        #expect(followers.count { !$0.isCaughtUp } == 0)
        #expect(followers.count { $0.transcript.newest.events.count != 2 } == 0)
        #expect(followers.allSatisfy { $0.lastPosition == "s1:2" })
        link.stop()
    }

    #if os(macOS)
    @Test func theRunnerIsToldWhetherSomeoneIsAtTheMacOnConnectingAndAsItChanges() async throws {
        // Arrange
        let link = RunnerLink(local: "Studio")
        let transport = ReplayingTransport()
        link.setAtComputer(true)

        // Act
        link.start(adopting: try await RunnerConnection.open(transport, hello: hello))
        try await waitUntil { link.status == .connected }
        let onConnecting = transport.atComputer
        link.setAtComputer(true)
        link.setAtComputer(false)
        try? await waitUntil { transport.atComputer.count > 1 }

        // Assert
        #expect(onConnecting == [true])
        #expect(transport.atComputer == [true, false])
        link.stop()
    }
    #endif

    @Test func aNewSessionKeepsTheEventsThatArriveWithItsAnswer() async throws {
        // Arrange
        let link = RunnerLink(local: "Studio")
        link.start(adopting: try await RunnerConnection.open(ReplayingTransport(), hello: hello))
        try await waitUntil { link.status == .connected }

        // Act
        var followers: [SessionFollower] = []
        for number in 0..<100 {
            followers.append(try await link.startSession(lineId: "claude", cwd: "/Users/example/\(number)"))
        }
        try? await waitUntil { followers.allSatisfy { $0.isCaughtUp && $0.lastPosition != nil } }

        // Assert
        #expect(followers.count { $0.transcript.newest.events.count != 2 } == 0)
        #expect(followers.allSatisfy { $0.isCaughtUp && $0.reads && $0.isOpenInLine })
        link.stop()
    }
}

/// A runner that answers `session/open` and `session/new` with the session's whole content in the
/// same read as the answer, and every other request with what the app needs to connect.
private final class ReplayingTransport: MessageTransport {
    let messages: AsyncThrowingStream<[Data], any Error>
    private let continuation: AsyncThrowingStream<[Data], any Error>.Continuation
    private let saidAtComputer = OSAllocatedUnfairLock(initialState: [Bool]())

    init() {
        (messages, continuation) = AsyncThrowingStream.makeStream()
    }

    /// What each `notifications/setAtComputer` said, in order.
    var atComputer: [Bool] { saidAtComputer.withLock { $0 } }

    func send(_ message: Data) async throws {
        let request = try JSONDecoder().decode(JSONValue.self, from: message)
        guard let id = request["id"], case .string(let method) = request["method"] else { return }
        if method == "notifications/setAtComputer", case .bool(let isAtComputer) = request["params"]?["atComputer"] {
            saidAtComputer.withLock { $0.append(isAtComputer) }
        }
        let answer: [String: JSONValue] = ["jsonrpc": .string("2.0"), "id": id, "result": try result(of: method, request["params"])]
        let batch = [.object(answer)] + (try replay(after: method, answer["result"]))
        continuation.yield(try batch.map { try JSONEncoder().encode($0) })
    }

    func close() {
        continuation.finish()
    }

    private func result(of method: String, _ params: JSONValue?) throws -> JSONValue {
        var sessionId: String?
        if case .string(let opened) = params?["sessionId"] { sessionId = opened }
        if method == "session/new" { sessionId = "claude:\(UUID().uuidString)" }
        let text = switch method {
        case "hello": #"{"protocolVersion": 1, "signedIn": true, "runner": {"name": "Studio"}}"#
        case "lines/list": #"{"lines": []}"#
        case "settings/get":
            #"{"settings": {"allowRunners": false, "closeIdleSessionsAfter": 30, "listenAddresses": [], "listenPort": 1}}"#
        case "devices/list": #"{"devices": []}"#
        case "sessions/list": #"{"sessions": []}"#
        case "projects/list": #"{"projects": []}"#
        case "session/open", "session/new":
            """
            {"replay": "full", "session": {"sessionId": "\(sessionId ?? "")", "lineId": "claude", "cwd": "/Users/example",
             "state": "idle", "pinned": false}}
            """
        default: "{}"
        }
        return try JSONValue(parsing: Data(text.utf8))
    }

    private func replay(after method: String, _ result: JSONValue?) throws -> [JSONValue] {
        guard method == "session/open" || method == "session/new",
              case .string(let sessionId) = result?["session"]?["sessionId"] else { return [] }
        let events = (1...2).map { number in
            """
            {"jsonrpc": "2.0", "method": "session/event", "params": {"sessionId": "\(sessionId)", "position": "s1:\(number)",
             "update": {"sessionUpdate": "agent_message_chunk", "messageId": "m_\(number)",
                        "content": {"type": "text", "text": "Done."}}}}
            """
        }
        let caughtUp = """
        {"jsonrpc": "2.0", "method": "session/caughtUp", "params": {"sessionId": "\(sessionId)", "position": "s1:2"}}
        """
        return try (events + [caughtUp]).map { try JSONValue(parsing: Data($0.utf8)) }
    }
}
