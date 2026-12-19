import Foundation
import Network
import Synchronization
import Testing
@testable import TrestleKit

/// Which of a runner's addresses a connection ends up on. Connections here are the addresses' names.
struct AddressRaceTests {
    private struct Unreachable: Error {}

    private let lan = "10.0.0.9:4485"
    private let tailscale = "100.115.153.27:4485"

    @Test func theLANWinsWhenItAnswersSoonAfterTailscale() async {
        let (winner, closed) = await race([tailscale: 0, lan: 50])
        #expect(winner == lan)
        #expect(closed == [tailscale])
    }

    @Test func tailscaleWinsOnceTheLANHasHadItsWait() async {
        let (winner, closed) = await race([tailscale: 0, lan: 60_000], directWait: .milliseconds(50))
        #expect(winner == tailscale)
        #expect(closed.isEmpty)
    }

    @Test func tailscaleDoesntWaitForALANThatFailed() async {
        let start = ContinuousClock.now
        let (before, _) = await race([tailscale: 50, lan: nil], directWait: .seconds(30))
        let (after, _) = await race([tailscale: 0, lan: nil], directWait: .seconds(30), failingAfter: 50)
        #expect(before == tailscale)
        #expect(after == tailscale)
        #expect(ContinuousClock.now - start < .seconds(10))
    }

    @Test func oneAddressAloneIsTakenAtOnce() async {
        let start = ContinuousClock.now
        let (winner, _) = await race([tailscale: 0], directWait: .seconds(30))
        #expect(winner == tailscale)
        #expect(ContinuousClock.now - start < .seconds(10))
    }

    @Test func noneAnsweringHasNoWinner() async {
        let (winner, closed) = await race([tailscale: nil, lan: nil])
        #expect(winner == nil)
        #expect(closed.isEmpty)
    }

    @Test func tailscaleAddressesAreToldFromOthers() throws {
        func route(_ address: String) throws -> AddressRace<String>.Route {
            .init(try #require(NetworkTransport.endpoint(address)))
        }
        for address in ["100.64.0.1:1", "100.127.255.254:1", "[fd7a:115c:a1e0::1]:1"] {
            #expect(try route(address) == .tailscale, "\(address)")
        }
        for address in ["100.63.0.1:1", "100.128.0.1:1", "10.0.0.9:1", "192.168.1.2:1", "[fd00::1]:1", "studio.local:1"] {
            #expect(try route(address) == .direct, "\(address)")
        }
    }

    /// Each address connects after so many milliseconds, or fails when it has none.
    private func race(
        _ addresses: [String: Int?], directWait: Duration = .seconds(10), failingAfter: Int = 0
    ) async -> (winner: String?, closed: [String]) {
        let closed = Mutex<[String]>([])
        let race = AddressRace<String>(directWait: directWait, timeout: .seconds(60)) { endpoint in
            let address = "\(endpoint)"
            guard case .some(.some(let delay)) = addresses[address] else {
                try await Task.sleep(for: .milliseconds(failingAfter))
                throw Unreachable()
            }
            try await Task.sleep(for: .milliseconds(delay))
            return address
        } close: { connection in
            closed.withLock { $0.append(connection) }
        }
        let result = await race.run(addresses.keys.compactMap(NetworkTransport.endpoint))
        return (result.winner?.connection, closed.withLock { $0 })
    }
}
