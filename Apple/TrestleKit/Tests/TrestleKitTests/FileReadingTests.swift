import Foundation
import Testing
@testable import TrestleKit

/// Reading a file on a runner's computer, in the chunks the runner sends (spec §7).
struct FileReadingTests {
    private let hello = ClientHello(name: "Trestle", version: "0.1.0", platform: "macOS")
    private let sessionId = "claude:4f9d2c1e-0000-4000-8000-000000000001"

    @Test func aFileIsReadInTheRunnersChunksAndAFolderOrMissingFileSaysWhy() async throws {
        // Arrange
        let transport = FixtureTransport(try Fixture.load("19-reading-files-from-a-session.json"), connection: "mac")
        let connection = try await RunnerConnection.open(transport, hello: hello)
        _ = try await connection.call("auth/token", ["deviceId": "d_2kq7", "token": "t_exampleToken0001"])
        let destination = FileManager.default.temporaryDirectory.appending(path: UUID().uuidString)
        defer { try? FileManager.default.removeItem(at: destination) }
        let progress = Progress()

        // Act
        let file = try await connection.startReading(sessionId: sessionId, path: "/home/example/Scratch/notes-app/build/screenshot.png")
        try await connection.read(file, to: destination) { progress.completedUnitCount = $0 }
        let ended = await #expect(throws: ProtocolError.self) {
            _ = try await connection.call("files/readChunk", ["readId": .string(file.readId), "offset": .number(40)] as [String: JSONValue])
        }
        let folder = await #expect(throws: ProtocolError.self) {
            _ = try await connection.startReading(sessionId: sessionId, path: "/home/example/Scratch/notes-app/build")
        }
        let missing = await #expect(throws: ProtocolError.self) {
            _ = try await connection.startReading(sessionId: sessionId, path: "/home/example/Scratch/notes-app/build/report.pdf")
        }

        // Assert
        #expect(transport.mismatch == nil)
        #expect(file.name == "screenshot.png")
        #expect(file.mimeType == "image/png")
        let data = try Data(contentsOf: destination)
        #expect(data.count == 69)
        #expect(data.prefix(4) == Data([0x89, 0x50, 0x4E, 0x47]))
        #expect(progress.completedUnitCount == 69)
        #expect(ended?.code == ProtocolError.notFound)
        #expect(folder?.code == ProtocolError.fileUnreadable)
        #expect(folder?.data?["reason"] == .string(RunnerFile.Unreadable.folder.rawValue))
        #expect(missing?.data?["reason"] == .string(RunnerFile.Unreadable.missing.rawValue))
    }
}
