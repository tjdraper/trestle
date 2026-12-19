import Foundation

/// What a client says about itself when it connects (spec §3).
public struct ClientHello: Sendable {
    public var name: String
    public var version: String
    /// Such as macOS, iPadOS, or iOS.
    public var platform: String
    /// False when no person can answer at this client. The apps always have one.
    public var interactive: Bool
    /// The build reported when signing in to a runner over the network, which warns before it
    /// expires (spec §4).
    public var app: AppBuild?

    public init(name: String, version: String, platform: String, interactive: Bool = true, app: AppBuild? = nil) {
        self.name = name
        self.version = version
        self.platform = platform
        self.interactive = interactive
        self.app = app
    }
}

/// A build of the app, as a device reports it when it signs in (spec §4).
public struct AppBuild: Codable, Sendable, Equatable {
    public let version: String
    public let build: String
    /// When the build stops opening, such as a TestFlight build's, or nil for one that doesn't.
    public let expiresAt: Date?

    public init(version: String, build: String, expiresAt: Date?) {
        self.version = version
        self.build = build
        self.expiresAt = expiresAt
    }

    /// Encodes a missing expiry as JSON's `null`, as the spec gives it.
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: CodingKeys.self)
        try container.encode(version, forKey: .version)
        try container.encode(build, forKey: .build)
        try container.encode(expiresAt, forKey: .expiresAt)
    }
}

/// The runner a connection reached, as it names itself.
public struct RunnerIdentity: Codable, Sendable, Equatable {
    public let name: String
    public let version: String?
    /// SHA-256 of the runner's public key, in base64, as the runner reports it on the Unix socket.
    /// Over TLS, the key the connection is pinned to is the one to trust.
    public let keyHash: String?

    /// The key hash's bytes, or nil from a runner that doesn't report one.
    public var pin: Data? {
        keyHash.flatMap { Data(base64Encoded: $0) }.flatMap { $0.count == 32 ? $0 : nil }
    }
}

/// One connection to a runner, from `hello` until it closes. Requests go out with `call`, and
/// everything the runner sends unasked comes through `notifications`, in order.
public actor RunnerConnection {
    /// The protocol version this client speaks.
    public static let protocolVersion = 1
    private static let pieces = "pieces"

    /// The notifications that arrived together, together, so a long replay reaches the main
    /// thread in a few hops rather than one per message.
    public nonisolated let notificationBatches: AsyncStream<[RunnerNotification]>
    private let notify: AsyncStream<[RunnerNotification]>.Continuation
    private let transport: any MessageTransport
    /// Requests waiting to be written, in the order they were made.
    private let outbox: AsyncStream<(id: Int, body: Data)>.Continuation
    private let outgoing: AsyncStream<(id: Int, body: Data)>

    /// The runner, once `hello` or signing in named it. Over TLS, `hello` leaves it out.
    public private(set) var runner: RunnerIdentity?
    /// True on the Unix socket from `hello` on, and over TLS once signed in.
    public private(set) var isSignedIn = false
    /// Whether the runner sends sessions in pieces (spec §9).
    public private(set) var sendsPieces = false
    /// When anything last came from the runner, even part of a message.
    public private(set) var lastArrival = ContinuousClock.now
    /// Why the runner said it closed the connection, from `connection/closing`.
    public private(set) var closingReason: ClosingReason?
    public private(set) var isClosed = false

    private var nextID = 0
    private var pending: [Int: PendingCall] = [:]
    /// Notifications read from the current batch, not yet passed on.
    private var arrived: [RunnerNotification] = []
    private var keepAlive: Task<Void, Never>?

    private init(transport: any MessageTransport) {
        self.transport = transport
        (notificationBatches, notify) = AsyncStream.makeStream()
        (outgoing, outbox) = AsyncStream.makeStream()
    }

    /// The same notifications one at a time. Read either this or `notificationBatches`, not both.
    public nonisolated var notifications: AsyncStream<RunnerNotification> {
        AsyncStream { continuation in
            let task = Task { [notificationBatches] in
                for await batch in notificationBatches {
                    for notification in batch { continuation.yield(notification) }
                }
                continuation.finish()
            }
            continuation.onTermination = { _ in task.cancel() }
        }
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
                for try await bodies in transport.messages {
                    self.receive(bodies)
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
            let features: [String]?
            let signedIn: Bool
            let runner: RunnerIdentity?
        }
        let answer = try await call("hello", Params(
            protocolVersion: Self.protocolVersion,
            features: [Self.pieces],
            client: .init(name: hello.name, version: hello.version, platform: hello.platform),
            interactive: hello.interactive
        ), as: Answer.self)
        guard answer.protocolVersion == Self.protocolVersion else {
            throw ConnectionError.unsupportedVersion(answer.protocolVersion)
        }
        sendsPieces = answer.features?.contains(Self.pieces) == true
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

    /// Sends a request and waits for its answer. `asNotification` also puts the answer in its place
    /// among the notifications, for a reader that has to handle it before the ones it causes, since
    /// nothing orders the caller getting the answer with the notifications.
    @discardableResult
    public func call(
        _ method: String, _ params: some Encodable = EmptyParams(),
        asNotification: (@Sendable (JSONValue) -> RunnerNotification?)? = nil
    ) async throws -> JSONValue {
        guard !isClosed else { throw ConnectionError.closed }
        nextID += 1
        let id = nextID
        let body = try ProtocolCoding.encoder.encode(Request(id: id, method: method, params: params))
        return try await withCheckedThrowingContinuation { answered in
            pending[id] = PendingCall(answered: answered, asNotification: asNotification)
            outbox.yield((id, body))
        }
    }

    public func close() {
        transport.close()
        finish()
    }

    private func fail(_ id: Int) {
        pending.removeValue(forKey: id)?.answered.resume(throwing: ConnectionError.closed)
    }

    private func finish() {
        guard !isClosed else { return }
        isClosed = true
        keepAlive?.cancel()
        outbox.finish()
        for call in pending.values { call.answered.resume(throwing: ConnectionError.closed) }
        pending.removeAll()
        notify.finish()
    }

    /// Messages from the runner: answers to requests, and notifications, which go on together.
    /// Anything that isn't one means the other side isn't speaking the protocol.
    private func receive(_ bodies: [Data]) {
        lastArrival = .now
        for body in bodies where !isClosed {
            receive(body)
        }
        flushNotifications()
    }

    private func receive(_ body: Data) {
        guard let message = try? JSONValue(parsing: body), case .object = message else {
            flushNotifications()
            close()
            return
        }
        switch message["method"] ?? .null {
        case .string(let method):
            let notification = RunnerNotification(method: method, params: message["params"].present ?? .object([:]))
            if case .closing(let reason) = notification { closingReason = reason }
            arrived.append(notification)
        case .null:
            // What arrived before an answer reaches the app before the caller does, as it was sent.
            flushNotifications()
            var error: ProtocolError?
            if let value = message["error"].present {
                guard let decoded = try? value.decode(as: ProtocolError.self) else {
                    close()
                    return
                }
                error = decoded
            }
            guard case .number(let number) = message["id"], let call = pending.removeValue(forKey: Int(number)) else { return }
            if let error {
                call.answered.resume(throwing: error)
            } else {
                let result = message["result"] ?? .null
                if let notification = call.asNotification?(result) { arrived.append(notification) }
                call.answered.resume(returning: result)
            }
        default:
            flushNotifications()
            close()
        }
    }

    private func flushNotifications() {
        guard !arrived.isEmpty else { return }
        notify.yield(arrived)
        arrived = []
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

private struct PendingCall {
    let answered: CheckedContinuation<JSONValue, any Error>
    let asNotification: (@Sendable (JSONValue) -> RunnerNotification?)?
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

private extension JSONValue? {
    /// The value, or nil for a missing one or JSON's `null`, as an optional field decodes.
    var present: JSONValue? { self == .null ? nil : self }
}
