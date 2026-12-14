import Foundation

/// What a client says about itself when it connects (spec §3).
public struct ClientHello: Sendable {
    public var name: String
    public var version: String
    /// Such as macOS, iPadOS, or iOS.
    public var platform: String
    /// False when no person can answer at this client. The apps always have one.
    public var interactive: Bool

    public init(name: String, version: String, platform: String, interactive: Bool = true) {
        self.name = name
        self.version = version
        self.platform = platform
        self.interactive = interactive
    }
}

/// The runner a connection reached, as it names itself.
public struct RunnerIdentity: Codable, Sendable, Equatable {
    public let name: String
    public let version: String?
}

/// One connection to a runner, from `hello` until it closes. Requests go out with `call`, and
/// everything the runner sends unasked comes through `notifications`, in order.
public actor RunnerConnection {
    /// The protocol version this client speaks.
    public static let protocolVersion = 1

    public nonisolated let notifications: AsyncStream<RunnerNotification>
    private let notify: AsyncStream<RunnerNotification>.Continuation
    private let transport: any MessageTransport
    /// Requests waiting to be written, in the order they were made.
    private let outbox: AsyncStream<(id: Int, body: Data)>.Continuation
    private let outgoing: AsyncStream<(id: Int, body: Data)>

    /// The runner, once `hello` or signing in named it. Over TLS, `hello` leaves it out.
    public private(set) var runner: RunnerIdentity?
    /// True on the Unix socket from `hello` on, and over TLS once signed in.
    public private(set) var isSignedIn = false
    /// Why the runner said it closed the connection, from `connection/closing`.
    public private(set) var closingReason: ClosingReason?
    public private(set) var isClosed = false

    private var nextID = 0
    private var pending: [Int: CheckedContinuation<JSONValue, any Error>] = [:]
    private var keepAlive: Task<Void, Never>?

    private init(transport: any MessageTransport) {
        self.transport = transport
        (notifications, notify) = AsyncStream.makeStream()
        (outgoing, outbox) = AsyncStream.makeStream()
    }

    /// Says hello over `transport`, closing it if the runner refuses.
    public static func open(_ transport: any MessageTransport, hello: ClientHello) async throws -> RunnerConnection {
        let connection = RunnerConnection(transport: transport)
        await connection.startReading()
        do {
            try await connection.sayHello(hello)
        } catch {
            await connection.close()
            throw error
        }
        return connection
    }

    private func startReading() {
        Task { [transport, outgoing] in
            for await (id, body) in outgoing {
                do {
                    try await transport.send(body)
                } catch {
                    self.fail(id)
                }
            }
        }
        Task { [transport] in
            do {
                for try await body in transport.messages {
                    self.receive(body)
                }
            } catch {
                // A malformed stream ends the connection the same as a closed one.
            }
            self.finish()
        }
    }

    private func sayHello(_ hello: ClientHello) async throws {
        struct Params: Encodable {
            let protocolVersion: Int
            let features: [String]
            let client: HelloClient
            let interactive: Bool
        }
        struct Answer: Decodable {
            let protocolVersion: Int
            let signedIn: Bool
            let runner: RunnerIdentity?
        }
        let answer = try await call("hello", Params(
            protocolVersion: Self.protocolVersion,
            features: [],
            client: .init(name: hello.name, version: hello.version, platform: hello.platform),
            interactive: hello.interactive
        ), as: Answer.self)
        guard answer.protocolVersion == Self.protocolVersion else {
            throw ConnectionError.unsupportedVersion(answer.protocolVersion)
        }
        isSignedIn = answer.signedIn
        runner = answer.runner
    }

    /// Sends a request and waits for its answer, decoded as `Answer`. A runner's error comes back as
    /// `ProtocolError`.
    public func call<Answer: Decodable>(
        _ method: String,
        _ params: some Encodable = EmptyParams(),
        as _: Answer.Type
    ) async throws -> Answer {
        try await call(method, params).decode(as: Answer.self)
    }

    /// Sends a request and waits for its answer.
    @discardableResult
    public func call(_ method: String, _ params: some Encodable = EmptyParams()) async throws -> JSONValue {
        guard !isClosed else { throw ConnectionError.closed }
        nextID += 1
        let id = nextID
        let body = try ProtocolCoding.encoder.encode(Request(id: id, method: method, params: params))
        return try await withCheckedThrowingContinuation { answered in
            pending[id] = answered
            outbox.yield((id, body))
        }
    }

    public func close() {
        transport.close()
        finish()
    }

    private func fail(_ id: Int) {
        pending.removeValue(forKey: id)?.resume(throwing: ConnectionError.closed)
    }

    private func finish() {
        guard !isClosed else { return }
        isClosed = true
        keepAlive?.cancel()
        outbox.finish()
        for answered in pending.values { answered.resume(throwing: ConnectionError.closed) }
        pending.removeAll()
        notify.finish()
    }

    private func receive(_ body: Data) {
        guard let message = try? ProtocolCoding.decoder.decode(IncomingMessage.self, from: body) else {
            close()
            return
        }
        if let method = message.method {
            let notification = RunnerNotification(method: method, params: message.params ?? .object([:]))
            if case .closing(let reason) = notification { closingReason = reason }
            notify.yield(notification)
        } else if case .number(let number) = message.id, let answered = pending.removeValue(forKey: Int(number)) {
            if let error = message.error {
                answered.resume(throwing: error)
            } else {
                answered.resume(returning: message.result ?? .null)
            }
        }
    }

    func signedIn(as runner: RunnerIdentity) {
        self.runner = runner
        isSignedIn = true
    }

    /// Keeps `task` running until the connection closes, replacing any task kept before.
    func signedIn(keepAlive task: Task<Void, Never>) {
        keepAlive?.cancel()
        keepAlive = isClosed ? nil : task
        if isClosed { task.cancel() }
    }
}

/// The parameters of a request that takes none.
public struct EmptyParams: Codable, Sendable, Equatable {
    public init() {}
}

private struct HelloClient: Encodable {
    let name, version, platform: String
}

private struct Request<Params: Encodable>: Encodable {
    let jsonrpc = "2.0"
    let id: Int
    let method: String
    let params: Params
}

/// A message from the runner: an answer to a request, or a notification.
private struct IncomingMessage: Decodable {
    let id: JSONValue?
    let method: String?
    let params: JSONValue?
    let result: JSONValue?
    let error: ProtocolError?
}
