import Foundation
import Testing
@testable import TrestleKit

/// Permission requests, forms, and taking a session over from a terminal, which a person answers
/// in an app's own interface (spec §5 and §10).
struct PersonRequestTests {
    private let hello = ClientHello(name: "Trestle", version: "0.1.0", platform: "macOS")

    @Test func anAnswerAfterAnotherDevicesIsRefusedNamingItAndAFormAnswerSaysAPersonChoseIt() async throws {
        // Arrange
        let transport = FixtureTransport(try Fixture.load("03-permission-answered-by-one-of-two-devices.json"), connection: "mac")
        let connection = try await RunnerConnection.open(transport, hello: hello)
        let id = "claude:8a1b3c5d-0000-4000-8000-000000000002"
        _ = try await connection.openSession(id)
        try await connection.prompt(sessionId: id, text: "Clean the build folder.", idempotencyKey: "k_91aa")

        // Act
        let refusal = await #expect(throws: ProtocolError.self) {
            try await connection.answerPermission("pr_5", optionId: "reject")
        }
        try await connection.answerForm("fm_2", action: "accept", content: ["keep": .string("cache")])
        var received: [RunnerNotification] = []
        for await notification in connection.notifications {
            received.append(notification)
            if case .formResolved = notification { break }
        }

        // Assert
        #expect(transport.mismatch == nil)
        #expect(refusal?.code == ProtocolError.alreadyAnswered)
        #expect(refusal?.data?["answeredBy"]?["name"] == .string("Example's iPhone"))
        #expect(transport.sent[3]["params"] == .object([
            "permissionId": .string("pr_5"),
            "outcome": .object(["outcome": .string("selected"), "optionId": .string("reject")]),
            "byPerson": .bool(true),
        ]))
        #expect(transport.sent[4]["params"]?["byPerson"] == .bool(true))
        let requested = received.compactMap { if case .permissionRequested(let request) = $0 { request } else { nil } }
        let resolved = received.compactMap { if case .permissionResolved(let resolution) = $0 { resolution } else { nil } }
        let form = received.compactMap { if case .formRequested(let request) = $0 { request } else { nil } }
        #expect(requested.map(\.permissionId) == ["pr_5"])
        #expect(resolved.first?.answeredBy?.name == "Example's iPhone")
        #expect(form.first?.request["requestedSchema"]?["required"] == .array([.string("keep")]))
    }

    @Test func aSessionATerminalHoldsIsRefusedPromptsUntilTakenOver() async throws {
        // Arrange
        let transport = FixtureTransport(try Fixture.load("11-held-by-terminal-then-taken-over-and-deleted.json"), connection: "mac")
        let connection = try await RunnerConnection.open(transport, hello: hello)
        let id = "claude:c0ffee00-0000-4000-8000-000000000003"
        let opened = try await connection.openSession(id)

        // Act
        let refusal = await #expect(throws: ProtocolError.self) {
            try await connection.prompt(sessionId: id, text: "Add a test too.", idempotencyKey: "k_c3")
        }
        try await connection.takeOver(id)

        // Assert
        #expect(transport.mismatch == nil)
        #expect(opened.session.status == .heldByTerminal)
        #expect(refusal?.code == ProtocolError.heldByTerminal)
    }
}
