import Foundation
import Testing
@testable import TrestleKit

/// Opening a session at its end and asking for the rest (spec §9, In pieces).
struct SessionPiecesTests {
    private let hello = ClientHello(name: "Trestle", version: "0.1.0", platform: "macOS")

    @Test func aLongSessionOpensAtItsEndAndTheRestComesInPieces() async throws {
        // Arrange
        let transport = FixtureTransport(try Fixture.load("23-opening-in-pieces.json"), connection: "phone")
        let connection = try await RunnerConnection.open(transport, hello: hello)
        let id = "claude:4f9d2c1e-0000-4000-8000-000000000001"

        // Act
        let opened = try await connection.openSession(id, readOnly: true, tail: 65536)
        let before = try #require(opened.earlier)
        let part = try await connection.part(of: id, around: "m_1", before: before, limit: 131_072)
        let between = try await connection.earlierPiece(of: id, before: before, after: "s7:2", limit: 131_072)
        let image = try await connection.imagePart(of: id, imageId: "s7:4:0", offset: 0, limit: 131_072)
        let refusal = await #expect(throws: ProtocolError.self) {
            try await connection.earlierPiece(of: id, before: "s5:8", limit: 131_072)
        }

        // Assert
        #expect(transport.mismatch == nil)
        #expect(transport.sent[0]["params"]?["features"] == .array([.string("pieces")]))
        #expect(await connection.sendsPieces)
        #expect(transport.sent[1]["params"]?["tail"] == .number(65536))
        let standing = try #require(opened.standing).map(\.notification)
        #expect(standing.count == 2)
        guard case .sessionEvent(let usage) = standing[0], case .permissionRequested(let request) = standing[1] else {
            Issue.record("expected the context use and a permission request, got \(standing)")
            return
        }
        #expect(usage.kind == "usage_update")
        #expect(request.permissionId == "pm_1")
        #expect(part.events.count == 2)
        #expect(part.earlier == nil)
        #expect(!part.reachesBefore)
        #expect(between.events.map { $0["params"]?["position"] } == (3...7).map { .string("s7:\($0)") })
        #expect(image.data.count == 70)
        #expect(image.size == 70)
        #expect(refusal?.data?["kind"] == .string("position"))
    }

    /// A runner from before pieces doesn't list the feature, and gets no size to send.
    @Test func aRunnerWithoutPiecesIsAskedForTheWholeSession() async throws {
        // Arrange
        let transport = FixtureTransport(try Fixture.load("17-following-without-reading.json"), connection: "mac")
        let connection = try await RunnerConnection.open(transport, hello: hello)
        let id = try await connection.sessions(subscribe: true)[0].sessionId

        // Act
        let opened = try await connection.openSession(id, readOnly: true, reading: false, tail: 65536)

        // Assert
        #expect(await !connection.sendsPieces)
        #expect(transport.sent[2]["params"]?["tail"] == nil)
        #expect(opened.earlier == nil)
    }
}
