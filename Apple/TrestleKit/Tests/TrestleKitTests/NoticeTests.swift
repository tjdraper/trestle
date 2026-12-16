import Foundation
import Testing
@testable import TrestleKit

struct NoticeTests {
    @Test func appReadsAUsageLimitFailedPairingsAndFoldersItCantUse() async throws {
        // Arrange
        let transport = FixtureTransport(try Fixture.load("21-notices.json"), connection: "mac")
        let connection = try await RunnerConnection.open(
            transport, hello: ClientHello(name: "Trestle", version: "2026.2", platform: "macOS")
        )

        // Act
        let lines = try await connection.lines()
        let status = try await connection.status()
        var notifications = connection.notifications.makeAsyncIterator()
        let changed = await notifications.next()
        let projects = await notifications.next()

        // Assert
        #expect(transport.mismatch == nil)
        let pool = try #require(lines.first?.quota?.pools.first)
        #expect(pool.isExhausted)
        #expect(pool.meters.first?.isExceeded == true)
        #expect(pool.meters.first?.resetsAt == ISO8601DateFormatter().date(from: "2026-12-16T15:00:00Z"))
        #expect(status.pairingFailures?.count == 3)
        guard case .runnerChanged(let runner) = changed else {
            Issue.record("expected runner/changed, got \(String(describing: changed))")
            return
        }
        #expect(runner.pairingFailures?.count == 4)
        guard case .projectsChanged(let listed) = projects else {
            Issue.record("expected projects/changed, got \(String(describing: projects))")
            return
        }
        #expect(listed.map(\.folderAccess) == [.denied, .waiting, .readable])
    }
}
