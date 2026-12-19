import Foundation
import Network

/// Tries every address of a runner at once, and takes the first that connects. One through Tailscale
/// gives the others `directWait` more to answer first, since it can go through a relay far slower
/// than the local network, and a connection stays on its address for as long as it lasts.
struct AddressRace<Connection: Sendable>: Sendable {
    enum Route: String, Sendable {
        case direct, tailscale

        /// Tailscale gives out addresses from 100.64.0.0/10 and fd7a:115c:a1e0::/48.
        init(_ endpoint: NWEndpoint) {
            let bytes: [UInt8] = switch endpoint {
            case .hostPort(.ipv4(let address), _): Array(address.rawValue)
            case .hostPort(.ipv6(let address), _): Array(address.rawValue)
            default: []
            }
            let isTailscale = bytes.count == 4
                ? bytes[0] == 100 && bytes[1] & 0xC0 == 64
                : bytes.starts(with: [0xFD, 0x7A, 0x11, 0x5C, 0xA1, 0xE0])
            self = isTailscale ? .tailscale : .direct
        }
    }

    struct Result: Sendable {
        var winner: (connection: Connection, route: Route)?
        /// Why each address that failed before the race ended did.
        var failures: [(route: Route, reason: String)] = []
    }

    private enum Event: Sendable {
        case connected(Connection, Route)
        case failed(Route, String)
        case directWaitOver
        case timedOut
    }

    let directWait: Duration
    let timeout: Duration
    let connect: @Sendable (NWEndpoint) async throws -> Connection
    let close: @Sendable (Connection) -> Void

    func run(_ endpoints: [NWEndpoint]) async -> Result {
        await withTaskGroup(of: Event.self) { group in
            for endpoint in endpoints { group.addTask { await attempt(endpoint) } }
            group.addTask {
                try? await Task.sleep(for: timeout)
                return .timedOut
            }
            var standing = Standing(unanswered: endpoints.map(Route.init), close: close)
            for await event in group {
                let wasHolding = standing.held != nil
                standing.receive(event)
                if standing.isOver {
                    group.cancelAll()
                } else if !wasHolding, standing.held != nil {
                    group.addTask {
                        try? await Task.sleep(for: directWait)
                        return .directWaitOver
                    }
                }
            }
            return standing.result
        }
    }

    private func attempt(_ endpoint: NWEndpoint) async -> Event {
        let route = Route(endpoint)
        do {
            return .connected(try await connect(endpoint), route)
        } catch {
            return .failed(route, String(describing: error))
        }
    }

    /// How the race stands after each event.
    private struct Standing {
        var unanswered: [Route]
        let close: @Sendable (Connection) -> Void
        var result = Result()
        /// The connection through Tailscale that waits for the others.
        var held: Connection?
        var isOver = false

        mutating func receive(_ event: Event) {
            if isOver {
                // The rest were cancelled, and one can connect just before it hears.
                if case .connected(let connection, _) = event { close(connection) }
                return
            }
            switch event {
            case let .connected(connection, route):
                answered(route)
                connected(connection, route)
            case let .failed(route, reason):
                answered(route)
                result.failures.append((route, reason))
                if !unanswered.contains(.direct) { takeHeld() }
            case .directWaitOver, .timedOut:
                takeHeld()
                isOver = true
            }
            if unanswered.isEmpty { isOver = true }
        }

        private mutating func connected(_ connection: Connection, _ route: Route) {
            if route == .direct || !unanswered.contains(.direct) {
                if let held { close(held) }
                held = nil
                win(connection, route)
            } else if held == nil {
                held = connection
            } else {
                close(connection)
            }
        }

        private mutating func takeHeld() {
            guard let held else { return }
            self.held = nil
            win(held, .tailscale)
        }

        private mutating func win(_ connection: Connection, _ route: Route) {
            result.winner = (connection, route)
            isOver = true
        }

        private mutating func answered(_ route: Route) {
            if let index = unanswered.firstIndex(of: route) { unanswered.remove(at: index) }
        }
    }
}
