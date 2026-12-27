import Foundation
import Testing
@testable import TrestleKit

struct ImportedSessionTests {
    private let hello = ClientHello(name: "Trestle", version: "0.1.0", platform: "macOS")

    @Test func anImportedSessionSaysWhereItsFromAndRefusesAPrompt() async throws {
        // Arrange
        let transport = FixtureTransport(try Fixture.load("25-importing-a-session.json"), connection: "mac")
        let connection = try await RunnerConnection.open(transport, hello: hello)
        _ = try await connection.sessions(subscribe: true)
        var notifications = connection.notifications.makeAsyncIterator()

        // Act
        let listed = await notifications.next()
        guard case .sessionsChanged(let changed, _) = listed, let imported = changed.first else {
            Issue.record("expected sessions/changed, got \(String(describing: listed))")
            return
        }
        let opened = try await connection.openSession(imported.sessionId)
        let refusal = await #expect(throws: ProtocolError.self) {
            try await connection.prompt(sessionId: imported.sessionId, text: "And after that?", idempotencyKey: "k_i1")
        }

        // Assert
        #expect(transport.mismatch == nil)
        #expect(imported.importedFrom == "Amp")
        #expect(imported.archived == true)
        #expect(opened.replay == "full")
        #expect(refusal?.code == -32602)
    }
}
