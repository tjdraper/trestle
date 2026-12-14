import Foundation
import Synchronization
@testable import TrestleKit

/// One exchange from `Protocol/fixtures/` (spec §16).
struct Fixture: Decodable {
    struct Step: Decodable {
        let connection: String
        let from: String
        let message: JSONValue
    }

    let exchange: [Step]

    static func load(_ name: String) throws -> Fixture {
        try JSONDecoder().decode(Fixture.self, from: Data(contentsOf: directory.appending(path: name)))
    }

    static func all() throws -> [(name: String, fixture: Fixture)] {
        try FileManager.default.contentsOfDirectory(atPath: directory.path(percentEncoded: false))
            .filter { $0.hasSuffix(".json") }
            .sorted()
            .map { ($0, try load($0)) }
    }

    static let directory = URL(filePath: #filePath)
        .deletingLastPathComponent()
        .appending(path: "../../../../Protocol/fixtures")
        .standardizedFileURL
}

/// Plays one connection of a fixture as the runner. Each request the client sends has to be the
/// fixture's next client message on that connection, by method, and gets the runner's messages that
/// follow it, with the answer's ID changed to the request's.
final class FixtureTransport: MessageTransport {
    private enum Step {
        case client(JSONValue)
        case runner(JSONValue)
    }

    let messages: AsyncThrowingStream<Data, any Error>
    private let continuation: AsyncThrowingStream<Data, any Error>.Continuation
    private struct Progress {
        var steps: [Step]
        var sent: [JSONValue] = []
        var mismatch: String?
    }

    private let state: Mutex<Progress>

    /// Where the client parted from the script, if it did.
    var mismatch: String? { state.withLock { $0.mismatch } }

    /// Every request the client sent, as JSON.
    var sent: [JSONValue] { state.withLock { $0.sent } }

    init(_ fixture: Fixture, connection: String) {
        let steps = fixture.exchange.filter { $0.connection == connection }.map {
            $0.from == "client" ? Step.client($0.message) : Step.runner($0.message)
        }
        state = Mutex(Progress(steps: steps))
        (messages, continuation) = AsyncThrowingStream.makeStream()
        deliverRunnerMessages(answering: nil, with: nil)
    }

    func send(_ message: Data) async throws {
        let request = try JSONDecoder().decode(JSONValue.self, from: message)
        let expected: JSONValue? = state.withLock { state in
            state.sent.append(request)
            guard case .client(let expected) = state.steps.first, expected["method"] == request["method"] else {
                state.mismatch = "sent \(request["method"] ?? .null) where the fixture doesn't"
                return nil
            }
            state.steps.removeFirst()
            return expected
        }
        guard let expected else {
            continuation.finish()
            return
        }
        deliverRunnerMessages(answering: expected["id"], with: request["id"])
    }

    func close() {
        continuation.finish()
    }

    /// Sends the runner's messages up to the next client message, giving the answer to the request
    /// just sent that request's ID.
    private func deliverRunnerMessages(answering fixtureID: JSONValue?, with id: JSONValue?) {
        let next: [JSONValue] = state.withLock { state in
            var out: [JSONValue] = []
            while case .runner(let message) = state.steps.first {
                out.append(message)
                state.steps.removeFirst()
            }
            return out
        }
        for var message in next {
            if let fixtureID, case .object(var fields) = message, fields["method"] == nil, fields["id"] == fixtureID {
                fields["id"] = id
                message = .object(fields)
            }
            // swiftlint:disable:next force_try
            continuation.yield(try! JSONEncoder().encode(message))
        }
    }
}

extension JSONValue {
    subscript(key: String) -> JSONValue? {
        if case .object(let fields) = self { fields[key] } else { nil }
    }
}
