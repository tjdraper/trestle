import Testing
@testable import TrestleKit

struct UpdateTests {
    @Test func appReadsTheRunnersBuildUpdatesItsHarnessAndRestartsIt() async throws {
        // Arrange
        let transport = FixtureTransport(try Fixture.load("20-updates.json"), connection: "mac")
        let connection = try await RunnerConnection.open(
            transport, hello: ClientHello(name: "Trestle", version: "2026.2", platform: "macOS")
        )

        // Act
        let status = try await connection.status()
        let lines = try await connection.lines()
        let updated = try await connection.updateHarness(lineId: "claude")
        let running = try await connection.restartRunner()

        // Assert
        #expect(transport.mismatch == nil)
        #expect(status.build == "2026.1")
        #expect(status.app == "/Applications/Trestle.app")
        #expect(lines.first?.harness?.latest == "2.1.331")
        #expect(lines.first?.harness?.updatable == true)
        #expect(updated.version == "2.1.331")
        #expect(updated.latest == nil)
        #expect(running == 1)
        #expect(transport.sent.first { $0["method"] == .string("line/harness/update") }?["params"]?["byPerson"] == .bool(true))
    }
}
