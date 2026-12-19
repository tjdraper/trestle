import Foundation
import Network
import os
import Synchronization

/// Carries whole messages to and from a runner. `NetworkTransport` is the real one, and tests play
/// fixtures through their own.
public protocol MessageTransport: Sendable {
    /// The messages the runner sends, in order, ending when the connection closes. Those that arrive
    /// together come together, so a long replay crosses to the main thread in a few hops rather than
    /// one per message. Nothing comes, as an empty list, when only part of a message has arrived.
    var messages: AsyncThrowingStream<[Data], any Error> { get }
    func send(_ message: Data) async throws
    func close()
}

/// A connection to a runner's Unix socket, or over TLS to one of its addresses.
public final class NetworkTransport: MessageTransport {
    public let messages: AsyncThrowingStream<[Data], any Error>
    private let continuation: AsyncThrowingStream<[Data], any Error>.Continuation
    private let connection: NWConnection
    private let reader = Mutex(Frame.Reader())

    private init(connection: NWConnection) {
        self.connection = connection
        (messages, continuation) = AsyncThrowingStream.makeStream()
    }

    /// Connects to the runner on this computer, through the socket in its data directory.
    public static func local(socketPath: String) async throws -> NetworkTransport {
        do {
            return try await connect(to: .unix(path: socketPath), using: .tcp)
        } catch {
            throw ConnectionError.unreachable
        }
    }

    /// Connects over TLS 1.3 to whichever of a runner's addresses answers first with the pinned key.
    /// Every address is tried at once, since a LAN address answers only on its LAN and a Tailscale
    /// address only while Tailscale is up. When both answer, the LAN is preferred.
    public static func network(addresses: [String], pin: Data) async throws -> NetworkTransport {
        let endpoints = addresses.compactMap(Self.endpoint)
        guard !endpoints.isEmpty else { throw ConnectionError.unreachable }
        let wrongKey = Mutex(false)
        let parameters = NWParameters(tls: PinnedKey.tlsOptions(pin: pin) { wrongKey.withLock { $0 = true } })

        let start = ContinuousClock.now
        let race = AddressRace<NetworkTransport>(directWait: directWait, timeout: permissionWait) { endpoint in
            try await connect(to: endpoint, using: parameters)
        } close: { $0.close() }
        let result = await race.run(endpoints)
        let milliseconds = Int((ContinuousClock.now - start) / .milliseconds(1))
        let failures = result.failures.map { "\($0.route.rawValue): \($0.reason)" }.joined(separator: ", ")
        guard let winner = result.winner else {
            logger.info("No address answered after \(milliseconds, privacy: .public) ms. \(failures, privacy: .public)")
            throw wrongKey.withLock { $0 } ? ConnectionError.wrongKey : ConnectionError.unreachable
        }
        let routes = Set(endpoints.map { AddressRace<NetworkTransport>.Route($0).rawValue }).sorted().joined(separator: ", ")
        logger.notice("""
        Connected over \(winner.route.rawValue, privacy: .public) after \(milliseconds, privacy: .public) ms, \
        having tried \(routes, privacy: .public). Failed: \(failures.isEmpty ? "none" : failures, privacy: .public)
        """)
        return winner.connection
    }

    private static let logger = Logger(subsystem: "trestle.app", category: "Connection")

    /// How much longer the LAN gets to answer once Tailscale has.
    private static let directWait = Duration.seconds(1)

    /// How long an address waits on macOS's Local Network prompt before the race gives up on it.
    /// Long enough for a person to read the prompt and allow it.
    private static let permissionWait = Duration.seconds(60)

    private static func connect(to endpoint: NWEndpoint, using parameters: NWParameters) async throws -> NetworkTransport {
        let transport = NetworkTransport(connection: NWConnection(to: endpoint, using: parameters))
        let waiting = Mutex<CheckedContinuation<Void, any Error>?>(nil)
        let failure = Mutex(AttemptFailure.stopped)
        try await withTaskCancellationHandler {
            try await withCheckedThrowingContinuation { ready in
                waiting.withLock { $0 = ready }
                transport.connection.stateUpdateHandler = { state in
                    switch state {
                    case .ready:
                        waiting.withLock { $0.take() }?.resume()
                    // A connection waits, retrying, while its path is down, as when a Tailscale
                    // address is offline. Racing the other addresses decides it instead. One
                    // waiting on the Local Network prompt goes on once the person allows it, so the
                    // first connection to a LAN address doesn't fail while the prompt is still up.
                    case .waiting(let error) where Self.awaitsLocalNetworkPermission(error):
                        break
                    case .waiting(let error), .failed(let error):
                        failure.withLock { $0 = AttemptFailure(error) }
                        transport.connection.cancel()
                    case .cancelled:
                        waiting.withLock { $0.take() }?.resume(throwing: failure.withLock { $0 })
                        transport.finish()
                    default:
                        break
                    }
                }
                transport.connection.start(queue: DispatchQueue(label: "trestle.connection"))
            }
        } onCancel: {
            transport.connection.cancel()
        }
        transport.receive()
        return transport
    }

    /// macOS reports a connection to a local address the app may not reach yet as a DNS policy
    /// denial, while its Local Network prompt is up or after it was denied.
    private static func awaitsLocalNetworkPermission(_ error: NWError) -> Bool {
        if case .dns(let code) = error { return code == DNSServiceErrorType(kDNSServiceErr_PolicyDenied) }
        return false
    }

    public func send(_ message: Data) async throws {
        let framed = try Frame.encode(message)
        try await withCheckedThrowingContinuation { (sent: CheckedContinuation<Void, any Error>) in
            connection.send(content: framed, completion: .contentProcessed { error in
                sent.resume(with: error == nil ? .success(()) : .failure(ConnectionError.closed))
            })
        }
    }

    public func close() {
        connection.cancel()
        finish()
    }

    private func finish(throwing error: (any Error)? = nil) {
        continuation.finish(throwing: error)
    }

    private func receive() {
        connection.receive(minimumIncompleteLength: 1, maximumLength: 1 << 16) { [self] data, _, isComplete, error in
            if let data, !data.isEmpty {
                do {
                    let bodies = try reader.withLock { try $0.append(data) }
                    continuation.yield(bodies)
                } catch {
                    // A message too large or empty means the other side isn't speaking the protocol.
                    connection.cancel()
                    finish(throwing: ConnectionError.malformed)
                    return
                }
            }
            if isComplete || error != nil {
                connection.cancel()
                finish()
                return
            }
            receive()
        }
    }

    /// An address as a runner gives it, `host:port`, with an IPv6 host in brackets.
    static func endpoint(_ address: String) -> NWEndpoint? {
        let host: Substring
        let port: Substring
        if address.hasPrefix("["), let close = address.firstIndex(of: "]") {
            host = address[address.index(after: address.startIndex)..<close]
            guard address[close...].hasPrefix("]:") else { return nil }
            port = address[address.index(close, offsetBy: 2)...]
        } else {
            guard let colon = address.lastIndex(of: ":") else { return nil }
            host = address[..<colon]
            port = address[address.index(after: colon)...]
        }
        guard !host.isEmpty, let number = UInt16(port), let port = NWEndpoint.Port(rawValue: number) else { return nil }
        return .hostPort(host: NWEndpoint.Host(String(host)), port: port)
    }
}

/// Why one address didn't connect, as the log gives it: the system's error code, and no address.
private enum AttemptFailure: Error, CustomStringConvertible {
    /// Stopped with no answer, such as once another address won.
    case stopped
    case posix(Int32)
    case dns(Int32)
    case tls(Int32)
    case other

    init(_ error: NWError) {
        self = switch error {
        case .posix(let code): .posix(code.rawValue)
        case .dns(let code): .dns(code)
        case .tls(let status): .tls(status)
        default: .other
        }
    }

    var description: String {
        switch self {
        case .stopped: "no answer"
        case .posix(let code): "posix \(code)"
        case .dns(let code): "dns \(code)"
        case .tls(let status): "tls \(status)"
        case .other: "other"
        }
    }
}
