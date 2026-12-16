import Foundation

/// A file on a runner's computer, such as one a session's agent wrote, from `files/read` (spec §7).
public struct RunnerFile: Decodable, Sendable, Equatable {
    public let readId: String
    public let name: String
    public let mimeType: String
    public let size: Int64
    public let chunkSize: Int

    /// The reasons in `fileUnreadable`'s `data.reason`.
    public enum Unreadable: String, Sendable {
        case missing, folder, notAFile, denied, changed
    }
}

extension RunnerConnection {
    /// Starts reading the file at `path`, an absolute path on the runner's computer. A path that
    /// can't be read throws `fileUnreadable` with the reason in `data.reason`.
    public func startReading(sessionId: String, path: String) async throws -> RunnerFile {
        let file = try await call("files/read", ["sessionId": sessionId, "path": path], as: RunnerFile.self)
        guard file.chunkSize > 0, file.size >= 0 else { throw ConnectionError.malformed }
        return file
    }

    /// Reads the whole file into `destination`, replacing anything there, calling `progress` with
    /// the bytes read after each chunk. A cancelled read leaves nothing at `destination`.
    public func read(_ file: RunnerFile, to destination: URL, progress: (@Sendable (Int64) -> Void)? = nil) async throws {
        guard FileManager.default.createFile(atPath: destination.path, contents: nil) else {
            throw CocoaError(.fileWriteUnknown)
        }
        do {
            let handle = try FileHandle(forWritingTo: destination)
            defer { try? handle.close() }
            try await readChunks(of: file) { chunk, read in
                try handle.write(contentsOf: chunk)
                progress?(read)
            }
        } catch {
            try? FileManager.default.removeItem(at: destination)
            throw error
        }
    }

    /// Reads the whole file into memory, for one small enough to hold, such as an image.
    public func readData(_ file: RunnerFile) async throws -> Data {
        var data = Data(capacity: Int(file.size))
        try await readChunks(of: file) { chunk, _ in data.append(chunk) }
        return data
    }

    private func readChunks(of file: RunnerFile, _ receive: (Data, Int64) throws -> Void) async throws {
        var offset: Int64 = 0
        while offset < file.size {
            try Task.checkCancellation()
            let answer = try await call("files/readChunk", [
                "readId": .string(file.readId), "offset": .number(Double(offset)),
            ] as [String: JSONValue])
            guard case .string(let text) = answer["data"], let chunk = Data(base64Encoded: text), !chunk.isEmpty,
                  offset + Int64(chunk.count) <= file.size else { throw ConnectionError.malformed }
            offset += Int64(chunk.count)
            try receive(chunk, offset)
        }
    }
}
